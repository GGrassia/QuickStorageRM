// Package usbweb implementa device.Device usando la "USB web interface"
// del reMarkable (http://10.11.99.1 quando il tablet è collegato via cavo
// e l'opzione è attiva in Impostazioni > Archiviazione).
//
// Endpoint usati:
//
//	GET|POST /documents/{folderID}   elenco cartella (imposta anche la cartella "corrente")
//	GET      /download/{id}/pdf       render PDF (firmware vecchi: /placeholder)
//	GET      /download/{id}/rmdoc     archivio nativo (firmware recenti)
//	POST     /upload                  multipart, campo "file", nella cartella corrente
package usbweb

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GGrassia/QuickStorageRM/device"
)

var contentTypes = map[string]string{
	".pdf":  "application/pdf",
	".epub": "application/epub+zip",
}

type Client struct {
	base    string
	http    *http.Client
	allowed []string

	// Il server tiene uno stato "cartella corrente" usato dall'upload:
	// serializziamo le operazioni per non mescolare richieste concorrenti.
	mu sync.Mutex
}

var _ device.Device = (*Client)(nil)

// New crea un client. host può essere "10.11.99.1" o "http://10.11.99.1".
// allowed sono le estensioni caricabili (nil = pdf ed epub).
func New(host string, allowed []string) *Client {
	if !strings.Contains(host, "://") {
		host = "http://" + host
	}
	if allowed == nil {
		allowed = []string{".pdf", ".epub"}
	}
	tr := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		ResponseHeaderTimeout: 2 * time.Minute, // i render PDF di quaderni lunghi possono richiedere tempo
	}
	return &Client{base: strings.TrimRight(host, "/"), http: &http.Client{Transport: tr}, allowed: allowed}
}

// ---- List -----------------------------------------------------------------

func (c *Client) List(ctx context.Context, folderID string) ([]device.Item, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.list(ctx, folderID)
}

func (c *Client) list(ctx context.Context, folderID string) ([]device.Item, error) {
	u := c.base + "/documents/" + url.PathEscape(folderID)
	var body []byte
	var err error
	// I firmware recenti accettano GET, quelli più vecchi vogliono POST.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		var status int
		body, status, err = c.fetch(ctx, method, u)
		if err != nil {
			return nil, err
		}
		if status == http.StatusOK {
			err = nil
			break
		}
		err = fmt.Errorf("elenco cartella: HTTP %d", status)
	}
	if err != nil {
		return nil, err
	}

	var raw []rawItem
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("risposta inattesa dal tablet: %w", err)
	}
	items := make([]device.Item, 0, len(raw))
	for _, r := range raw {
		if r.ID == "trash" || r.Parent == "trash" {
			continue
		}
		items = append(items, r.toItem())
	}
	return items, nil
}

func (c *Client) fetch(ctx context.Context, method, u string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, connErr(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return b, resp.StatusCode, err
}

// ---- Download -------------------------------------------------------------

func (c *Client) Download(ctx context.Context, id string, f device.Format, w io.Writer) error {
	var paths []string
	switch f {
	case device.FormatPDF, "":
		paths = []string{"pdf", "placeholder"}
	case device.FormatRmdoc:
		paths = []string{"rmdoc"}
	default:
		return fmt.Errorf("formato non supportato: %q", f)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var lastStatus int
	for _, p := range paths {
		u := fmt.Sprintf("%s/download/%s/%s", c.base, url.PathEscape(id), p)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return connErr(err)
		}
		if resp.StatusCode != http.StatusOK {
			lastStatus = resp.StatusCode
			resp.Body.Close()
			continue
		}
		_, err = io.Copy(w, resp.Body)
		resp.Body.Close()
		return err
	}
	if f == device.FormatRmdoc {
		return fmt.Errorf("download rmdoc non disponibile (HTTP %d): serve un firmware più recente, usa -f pdf", lastStatus)
	}
	return fmt.Errorf("download fallito: HTTP %d", lastStatus)
}

// ---- Upload ---------------------------------------------------------------

func (c *Client) Upload(ctx context.Context, folderID, filename string, r io.Reader, size int64) error {
	ext := strings.ToLower(filepath.Ext(filename))
	if !c.canUpload(ext) {
		return fmt.Errorf("%s: tipo non supportato (ammessi: %s)", filename, strings.Join(c.allowed, ", "))
	}
	ctype := contentTypes[ext]
	if ctype == "" {
		ctype = "application/octet-stream"
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Il tablet carica nella "cartella corrente": ci posizioniamo elencandola.
	if _, err := c.list(ctx, folderID); err != nil {
		return err
	}

	// Corpo multipart costruito come head + file + tail, così conosciamo la
	// Content-Length senza caricare il file in memoria (niente chunked encoding).
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, quoteEscaper.Replace(filepath.Base(filename))))
	h.Set("Content-Type", ctype)
	if _, err := mw.CreatePart(h); err != nil {
		return err
	}
	head := append([]byte(nil), buf.Bytes()...)
	buf.Reset()
	if err := mw.Close(); err != nil {
		return err
	}
	tail := buf.Bytes()

	body := io.MultiReader(bytes.NewReader(head), io.LimitReader(r, size), bytes.NewReader(tail))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/upload", body)
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(head)) + size + int64(len(tail))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", c.base)
	req.Header.Set("Referer", c.base+"/")

	resp, err := c.http.Do(req)
	if err != nil {
		return connErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("upload fallito: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

func (c *Client) canUpload(ext string) bool {
	for _, a := range c.allowed {
		if a == ext {
			return true
		}
	}
	return false
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"")

// ---- JSON del tablet ------------------------------------------------------

type rawItem struct {
	ID             string  `json:"ID"`
	VissibleName   string  `json:"VissibleName"` // sic, refuso nell'API originale
	VisibleName    string  `json:"VisibleName"`
	Type           string  `json:"Type"`
	Parent         string  `json:"Parent"`
	FileType       string  `json:"fileType"`
	ModifiedClient string  `json:"ModifiedClient"`
	PageCount      flexInt `json:"pageCount"`
	SizeInBytes    flexInt `json:"sizeInBytes"`
}

func (r rawItem) toItem() device.Item {
	name := r.VissibleName
	if name == "" {
		name = r.VisibleName
	}
	it := device.Item{
		ID:       r.ID,
		Name:     name,
		Parent:   r.Parent,
		IsFolder: r.Type == "CollectionType",
		FileType: r.FileType,
		Size:     int64(r.SizeInBytes),
		Pages:    int(r.PageCount),
	}
	if t, err := time.Parse(time.RFC3339Nano, r.ModifiedClient); err == nil {
		it.Modified = t
	}
	return it
}

// flexInt accetta sia 123 sia "123".
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		*f = 0 // campo non critico: lo ignoriamo
		return nil
	}
	*f = flexInt(n)
	return nil
}

func connErr(err error) error {
	return fmt.Errorf("%w\n  → il tablet è collegato via USB, sbloccato, e con 'USB web interface' attiva in Impostazioni > Archiviazione?", err)
}
