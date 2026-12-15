package usbweb

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GGrassia/QuickStorageRM/device"
)

// fakeTablet emula la USB web interface (stile firmware vecchio: solo POST su /documents).
func fakeTablet(t *testing.T) (*httptest.Server, *string, *[]byte) {
	current := ""
	var uploaded []byte
	mux := http.NewServeMux()
	mux.HandleFunc("/documents/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		current = strings.TrimPrefix(r.URL.Path, "/documents/")
		switch current {
		case "":
			io.WriteString(w, `[{"ID":"f1","VissibleName":"Libri","Type":"CollectionType","Parent":""},
			                    {"ID":"d1","VissibleName":"Note","Type":"DocumentType","fileType":"notebook","sizeInBytes":"2048","pageCount":3,"ModifiedClient":"2024-01-02T03:04:05.678Z"}]`)
		case "f1":
			io.WriteString(w, `[{"ID":"d2","VissibleName":"Dune","Type":"DocumentType","fileType":"epub","sizeInBytes":1000,"Parent":"f1"}]`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	mux.HandleFunc("/download/d2/placeholder", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "%PDF-dune") })
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength <= 0 || current != "f1" {
			t.Errorf("upload: len=%d folder=%q", r.ContentLength, current)
		}
		f, h, err := r.FormFile("file")
		if err != nil {
			t.Fatal(err)
		}
		if h.Filename != "a.pdf" || h.Header.Get("Content-Type") != "application/pdf" {
			t.Errorf("header inattesi: %v %v", h.Filename, h.Header)
		}
		uploaded, _ = io.ReadAll(f)
	})
	return httptest.NewServer(mux), &current, &uploaded
}

func TestClient(t *testing.T) {
	srv, _, uploaded := fakeTablet(t)
	defer srv.Close()
	c := New(srv.URL, nil)
	ctx := context.Background()

	it, err := device.Resolve(ctx, c, "/Libri/Dune")
	if err != nil {
		t.Fatal(err)
	}
	if it.ID != "d2" || it.Size != 1000 || it.FileType != "epub" {
		t.Fatalf("item: %+v", it)
	}

	root, _ := c.List(ctx, "")
	if root[1].Size != 2048 || root[1].Pages != 3 || root[1].Modified.IsZero() {
		t.Fatalf("parse: %+v", root[1])
	}

	var buf bytes.Buffer
	if err := c.Download(ctx, "d2", device.FormatPDF, &buf); err != nil || buf.String() != "%PDF-dune" {
		t.Fatalf("download: %v %q", err, buf.String())
	}

	data := []byte("%PDF-1.4 ciao")
	if err := c.Upload(ctx, "f1", "a.pdf", bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(*uploaded, data) {
		t.Fatalf("uploaded %q", *uploaded)
	}
	if err := c.Upload(ctx, "f1", "a.docx", bytes.NewReader(data), 1); err == nil {
		t.Fatal("docx dovrebbe essere rifiutato")
	}

	var paths []string
	device.Walk(ctx, c, device.Root, func(rel string, _ device.Item) error { paths = append(paths, rel); return nil })
	if strings.Join(paths, ",") != "Libri,Libri/Dune,Note" {
		t.Fatalf("walk: %v", paths)
	}
}
