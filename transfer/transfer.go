// Package transfer contiene la logica di download/upload condivisa tra CLI e GUI:
// download ricorsivi, salto dei file già aggiornati, scritture atomiche,
// controllo dei duplicati in upload.
package transfer

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/GGrassia/QuickStorageRM/device"
)

// Logger riceve messaggi di avanzamento leggibili (può essere nil).
type Logger func(msg string)

type Stats struct {
	Done, Skipped, Failed int
}

func (s Stats) String() string {
	return fmt.Sprintf("completati %d, saltati %d, errori %d", s.Done, s.Skipped, s.Failed)
}

// Download scarica un documento o una cartella (ricorsivamente) in outDir.
// Una cartella "X" finisce in outDir/X/...; la radice direttamente in outDir.
func Download(ctx context.Context, dev device.Device, it device.Item, f device.Format, outDir string, force bool, log Logger) (Stats, error) {
	var st Stats
	one := func(doc device.Item, rel string) {
		local := filepath.Join(outDir, LocalPath(rel)+"."+string(f))
		if !force && UpToDate(local, doc.Modified) {
			st.Skipped++
			return
		}
		logf(log, "↓ %s", rel)
		if err := DownloadTo(ctx, dev, doc, f, local); err != nil {
			logf(log, "✗ %s: %v", rel, err)
			st.Failed++
			return
		}
		st.Done++
	}

	if !it.IsFolder {
		one(it, it.Name)
		return st, ctx.Err()
	}
	base := it.Name
	if it.ID == device.RootID {
		base = ""
	}
	err := device.Walk(ctx, dev, it, func(rel string, sub device.Item) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !sub.IsFolder {
			one(sub, path.Join(base, rel))
		}
		return nil
	})
	return st, err
}

// DownloadTo scarica un documento su un file locale in modo atomico
// e ne imposta la data di modifica a quella del tablet.
func DownloadTo(ctx context.Context, dev device.Device, it device.Item, f device.Format, local string) error {
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(local), ".quickstoragerm-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op dopo il rename
	if err := dev.Download(ctx, it.ID, f, tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// CreateTemp crea il file con permessi 0600: usiamo quelli normali di un file scaricato.
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), local); err != nil {
		return err
	}
	if !it.Modified.IsZero() {
		os.Chtimes(local, it.Modified, it.Modified)
	}
	return nil
}

// Upload carica file locali (le cartelle contribuiscono con i loro PDF/EPUB
// di primo livello) nella cartella folderID, saltando i nomi già presenti.
func Upload(ctx context.Context, dev device.Device, folderID string, paths []string, force bool, log Logger) (Stats, error) {
	var st Stats
	files, err := ExpandLocal(paths)
	if err != nil {
		return st, err
	}
	existing := map[string]bool{}
	items, err := dev.List(ctx, folderID)
	if err != nil {
		return st, err
	}
	for _, it := range items {
		existing[it.Name] = true
	}

	for _, p := range files {
		if err := ctx.Err(); err != nil {
			return st, err
		}
		base := filepath.Base(p)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if existing[name] && !force {
			logf(log, "= %s (già presente)", base)
			st.Skipped++
			continue
		}
		logf(log, "↑ %s", base)
		if err := uploadFile(ctx, dev, folderID, p); err != nil {
			logf(log, "✗ %s: %v", base, err)
			st.Failed++
			continue
		}
		existing[name] = true
		st.Done++
	}
	return st, nil
}

func uploadFile(ctx context.Context, dev device.Device, folderID, p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	return dev.Upload(ctx, folderID, filepath.Base(p), f, info.Size())
}

// ExpandLocal: i file restano tali (con espansione dei wildcard), le cartelle
// diventano i loro PDF/EPUB di primo livello.
func ExpandLocal(args []string) ([]string, error) {
	var out []string
	for _, a := range args {
		matches, _ := filepath.Glob(a)
		if len(matches) == 0 {
			matches = []string{a}
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil {
				return nil, err
			}
			if !info.IsDir() {
				out = append(out, m)
				continue
			}
			entries, err := os.ReadDir(m)
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				ext := strings.ToLower(filepath.Ext(e.Name()))
				if !e.IsDir() && (ext == ".pdf" || ext == ".epub") {
					out = append(out, filepath.Join(m, e.Name()))
				}
			}
		}
	}
	return out, nil
}

// UpToDate: il file locale esiste e non è più vecchio della versione sul tablet.
func UpToDate(local string, remote time.Time) bool {
	info, err := os.Stat(local)
	if err != nil || remote.IsZero() {
		return false
	}
	return !info.ModTime().Before(remote.Truncate(time.Second))
}

// LocalPath rende sicuro per il filesystem ogni segmento di un percorso remoto.
func LocalPath(rel string) string {
	parts := device.SplitPath(rel)
	for i, p := range parts {
		parts[i] = Sanitize(p)
	}
	return filepath.Join(parts...)
}

func Sanitize(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, ". ")
	if name == "" {
		name = "_"
	}
	return name
}

func logf(log Logger, format string, a ...any) {
	if log != nil {
		log(fmt.Sprintf(format, a...))
	}
}
