package main

import (
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// Avvia la GUI con il renderer di test contro un tablet finto, naviga in una
// cartella e (se QSRM_SHOT è impostata) salva uno screenshot PNG.
func TestGUI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/documents/") {
		case "":
			io.WriteString(w, `[{"ID":"f1","VissibleName":"Libri","Type":"CollectionType"},
				{"ID":"d1","VissibleName":"Appunti riunione","Type":"DocumentType","fileType":"notebook","sizeInBytes":"204800","pageCount":12,"ModifiedClient":"2026-12-01T10:04:05Z"},
				{"ID":"d3","VissibleName":"Paper - Attention is all you need","Type":"DocumentType","fileType":"pdf","sizeInBytes":"2204800","pageCount":15}]`)
		case "f1":
			io.WriteString(w, `[{"ID":"d2","VissibleName":"Dune","Type":"DocumentType","fileType":"epub","sizeInBytes":1000000,"pageCount":600}]`)
		}
	}))
	defer srv.Close()

	a := test.NewApp()
	a.Settings().SetTheme(theme.DefaultTheme())
	u := &ui{app: a, win: a.NewWindow("QuickStorageRM"), sel: -1}
	u.build()
	u.win.Resize(fyne.NewSize(720, 560))
	u.host.SetText(strings.TrimPrefix(srv.URL, "http://"))
	u.connect()
	waitFor(t, func() bool { return len(u.items) == 3 && u.cancel == nil })

	if u.pathLbl.Text != "/" {
		t.Fatalf("path %q", u.pathLbl.Text)
	}
	shot(t, u, "gui-root.png")

	u.list.Select(0) // tocco su "Libri" = apri cartella
	waitFor(t, func() bool { return u.pathLbl.Text == "/Libri" && u.cancel == nil })
	if len(u.items) != 1 || u.items[0].Name != "Dune" {
		t.Fatalf("items %+v", u.items)
	}
	u.list.Select(0) // tocco su documento = selezione
	if u.sel != 0 || u.getSel.Disabled() {
		t.Fatal("selezione documento non abilita il download")
	}
	shot(t, u, "gui-libri.png")
}

// TestGUILive collega la GUI a un tablet vero (QSRM_LIVE_HOST=10.11.99.1)
// e apre la prima cartella. Salta se la variabile non è impostata.
func TestGUILive(t *testing.T) {
	host := os.Getenv("QSRM_LIVE_HOST")
	if host == "" {
		t.Skip("QSRM_LIVE_HOST non impostata")
	}
	a := test.NewApp()
	a.Settings().SetTheme(theme.DefaultTheme())
	u := &ui{app: a, win: a.NewWindow("QuickStorageRM"), sel: -1}
	u.build()
	u.win.Resize(fyne.NewSize(720, 560))
	u.host.SetText(host)
	u.connect()
	waitFor(t, func() bool { return u.cancel == nil && len(u.stack) == 1 && len(u.items) > 0 })
	t.Logf("radice: %d elementi", len(u.items))
	shot(t, u, "live-root.png")

	for i, it := range u.items {
		if it.IsFolder {
			u.list.Select(i)
			want := "/" + it.Name
			waitFor(t, func() bool { return u.cancel == nil && u.pathLbl.Text == want })
			t.Logf("%s: %d elementi", u.pathLbl.Text, len(u.items))
			shot(t, u, "live-folder.png")
			break
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ok := false
		fyne.DoAndWait(func() { ok = cond() })
		if ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timeout")
}

func shot(t *testing.T, u *ui, name string) {
	dir := os.Getenv("QSRM_SHOT")
	if dir == "" {
		return
	}
	f, err := os.Create(dir + string(os.PathSeparator) + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, u.win.Canvas().Capture())
}
