// Package device definisce il modello astratto di un tablet reMarkable,
// indipendente dal trasporto (USB web interface, SSH/Wi-Fi, cloud...).
//
// Tutto il resto dell'app (CLI, futura GUI desktop/mobile) parla solo con
// l'interfaccia Device: per aggiungere un nuovo trasporto o un nuovo modello
// basta fornire un'altra implementazione.
package device

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// Item è un documento o una cartella sul tablet.
type Item struct {
	ID       string
	Name     string
	Parent   string
	IsFolder bool
	FileType string // "pdf", "epub", "notebook", ... (vuoto per le cartelle)
	Size     int64
	Pages    int
	Modified time.Time
}

// Format è il formato in cui scaricare un documento.
type Format string

const (
	FormatPDF   Format = "pdf"   // render PDF (con annotazioni)
	FormatRmdoc Format = "rmdoc" // archivio nativo reMarkable (firmware recenti)
)

// RootID identifica la cartella radice ("My files").
const RootID = ""

// Root è lo pseudo-elemento che rappresenta la radice.
var Root = Item{ID: RootID, Name: "/", IsFolder: true}

var ErrNotFound = errors.New("non trovato")

// Device è ciò che ogni trasporto deve implementare.
type Device interface {
	// List restituisce il contenuto (non ricorsivo) di una cartella.
	List(ctx context.Context, folderID string) ([]Item, error)
	// Download scrive il documento id nel formato richiesto su w.
	Download(ctx context.Context, id string, f Format, w io.Writer) error
	// Upload carica un file nella cartella folderID. size è la dimensione in byte di r.
	Upload(ctx context.Context, folderID, filename string, r io.Reader, size int64) error
}

// HumanSize formatta una dimensione in byte (vuoto se sconosciuta).
func HumanSize(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
}

// SplitPath trasforma "/Libri/Romanzi" in ["Libri", "Romanzi"].
func SplitPath(p string) []string {
	p = strings.Trim(path.Clean("/"+strings.ReplaceAll(p, "\\", "/")), "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// Resolve trova l'elemento corrispondente a un percorso leggibile ("/Libri/Dune").
func Resolve(ctx context.Context, d Device, p string) (Item, error) {
	cur := Root
	parts := SplitPath(p)
	for i, part := range parts {
		if !cur.IsFolder {
			return Item{}, fmt.Errorf("%q: %q non è una cartella", p, cur.Name)
		}
		items, err := d.List(ctx, cur.ID)
		if err != nil {
			return Item{}, err
		}
		found := false
		for _, it := range items {
			if it.Name == part {
				cur, found = it, true
				break
			}
		}
		if !found {
			return Item{}, fmt.Errorf("%q: %w (manca %q)", p, ErrNotFound, strings.Join(parts[:i+1], "/"))
		}
	}
	return cur, nil
}

// Walk visita ricorsivamente il contenuto di folder; rel è il percorso
// relativo a folder (es. "Romanzi/Dune").
func Walk(ctx context.Context, d Device, folder Item, fn func(rel string, it Item) error) error {
	var walk func(id, prefix string) error
	walk = func(id, prefix string) error {
		items, err := d.List(ctx, id)
		if err != nil {
			return err
		}
		for _, it := range items {
			rel := path.Join(prefix, it.Name)
			if err := fn(rel, it); err != nil {
				return err
			}
			if it.IsFolder {
				if err := walk(it.ID, rel); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(folder.ID, "")
}
