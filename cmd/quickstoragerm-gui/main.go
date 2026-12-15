// quickstoragerm-gui: interfaccia grafica (Fyne) per trasferire file da/verso il reMarkable.
// Stesso codice per Windows, macOS, Linux, Android e iOS.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/GGrassia/QuickStorageRM/device"
	"github.com/GGrassia/QuickStorageRM/transfer"
	"github.com/GGrassia/QuickStorageRM/transport/usbweb"
)

const (
	prefModel  = "model"
	prefHost   = "host"
	prefOutDir = "outDir"
	prefFormat = "format"
)

type ui struct {
	app fyne.App
	win fyne.Window

	dev   device.Device
	stack []device.Item // percorso corrente; stack[0] è la radice
	items []device.Item
	sel   int // indice del documento selezionato, -1 se nessuno

	// widget
	model    *widget.Select
	host     *widget.Entry
	pathLbl  *widget.Label
	list     *widget.List
	format   *widget.Select
	status   *widget.Label
	progress *widget.ProgressBarInfinite
	cancelB  *widget.Button
	getSel   *widget.Button
	actions  []fyne.Disableable

	cancel context.CancelFunc
}

func main() {
	a := app.NewWithID("com.ggrassia.quickstoragerm")
	u := &ui{app: a, win: a.NewWindow("QuickStorageRM"), sel: -1}
	u.build()
	u.win.Resize(fyne.NewSize(720, 560))
	u.connect()
	u.win.ShowAndRun()
}

// ---- costruzione interfaccia ----------------------------------------------

func (u *ui) build() {
	prefs := u.app.Preferences()

	var names []string
	for _, m := range device.Models {
		names = append(names, m.Name)
	}
	u.model = widget.NewSelect(names, nil)
	m, _ := device.LookupModel(prefs.StringWithFallback(prefModel, "rm2"))
	u.model.SetSelected(m.Name)

	u.host = widget.NewEntry()
	u.host.SetPlaceHolder(device.DefaultUSBHost)
	u.host.SetText(prefs.String(prefHost))
	u.host.OnSubmitted = func(string) { u.connect() }

	connectB := widget.NewButtonWithIcon("Connetti", theme.LoginIcon(), u.connect)
	top := container.NewBorder(nil, nil, u.model, connectB, u.host)

	backB := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), u.goUp)
	homeB := widget.NewButtonWithIcon("", theme.HomeIcon(), func() { u.open(u.stack[:1]) })
	refreshB := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), u.refresh)
	u.pathLbl = widget.NewLabel("/")
	u.pathLbl.Truncation = fyne.TextTruncateEllipsis
	nav := container.NewBorder(nil, nil, container.NewHBox(backB, homeB), refreshB, u.pathLbl)

	u.list = widget.NewList(
		func() int { return len(u.items) },
		func() fyne.CanvasObject {
			name := widget.NewLabel("nome")
			name.Truncation = fyne.TextTruncateEllipsis
			return container.NewBorder(nil, nil, widget.NewIcon(theme.FolderIcon()), widget.NewLabel("dettagli"), name)
		},
		func(id widget.ListItemID, o fyne.CanvasObject) {
			it := u.items[id]
			c := o.(*fyne.Container)
			name := c.Objects[0].(*widget.Label)
			icon := c.Objects[1].(*widget.Icon)
			detail := c.Objects[2].(*widget.Label)
			defer c.Refresh() // ricalcola il layout: la larghezza dei dettagli cambia
			name.SetText(it.Name)
			if it.IsFolder {
				icon.SetResource(theme.FolderIcon())
				detail.SetText("")
				return
			}
			icon.SetResource(theme.FileIcon())
			parts := []string{it.FileType}
			if it.Pages > 0 {
				parts = append(parts, fmt.Sprintf("%d pag.", it.Pages))
			}
			if s := device.HumanSize(it.Size); s != "" {
				parts = append(parts, s)
			}
			if !it.Modified.IsZero() {
				parts = append(parts, it.Modified.Local().Format("02/01/06 15:04"))
			}
			detail.SetText(strings.Join(parts, " · "))
		},
	)
	// Tocco su cartella = apri; tocco su documento = seleziona (comodo anche su mobile).
	u.list.OnSelected = func(id widget.ListItemID) {
		it := u.items[id]
		if it.IsFolder {
			u.list.UnselectAll()
			u.open(append(append([]device.Item{}, u.stack...), it))
			return
		}
		u.sel = id
		u.getSel.Enable()
	}
	u.list.OnUnselected = func(widget.ListItemID) {
		u.sel = -1
		u.getSel.Disable()
	}

	u.format = widget.NewSelect([]string{string(device.FormatPDF), string(device.FormatRmdoc)}, func(s string) {
		prefs.SetString(prefFormat, s)
	})
	u.format.SetSelected(prefs.StringWithFallback(prefFormat, string(device.FormatPDF)))

	uploadB := widget.NewButtonWithIcon("Carica file…", theme.UploadIcon(), u.pickUpload)
	u.getSel = widget.NewButtonWithIcon("Scarica selezionato", theme.DownloadIcon(), func() {
		if u.sel >= 0 {
			u.download(u.items[u.sel])
		}
	})
	u.getSel.Disable()
	getDirB := widget.NewButtonWithIcon("Scarica cartella", theme.DownloadIcon(), func() { u.download(u.current()) })

	u.status = widget.NewLabel("Trascina qui PDF/EPUB per caricarli nella cartella corrente")
	u.status.Truncation = fyne.TextTruncateEllipsis
	u.progress = widget.NewProgressBarInfinite()
	u.progress.Hide()
	u.progress.Stop()
	u.cancelB = widget.NewButtonWithIcon("Annulla", theme.CancelIcon(), func() {
		if u.cancel != nil {
			u.cancel()
		}
	})
	u.cancelB.Hide()

	actions := container.NewHBox(uploadB, u.getSel, getDirB, widget.NewLabel("Formato:"), u.format)
	bottom := container.NewVBox(
		container.NewHScroll(actions),
		u.progress,
		container.NewBorder(nil, nil, nil, u.cancelB, u.status),
	)

	u.actions = []fyne.Disableable{u.model, u.host, connectB, backB, homeB, refreshB, uploadB, getDirB, u.format}
	u.win.SetContent(container.NewBorder(container.NewVBox(top, nav, widget.NewSeparator()), bottom, nil, nil, u.list))
	u.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) { u.upload(uris) })
}

// ---- stato e navigazione --------------------------------------------------

func (u *ui) current() device.Item { return u.stack[len(u.stack)-1] }

func (u *ui) selectedModel() device.Model {
	for _, m := range device.Models {
		if m.Name == u.model.Selected {
			return m
		}
	}
	m, _ := device.LookupModel("rm2")
	return m
}

func (u *ui) connect() {
	m := u.selectedModel()
	addr := strings.TrimSpace(u.host.Text)
	if addr == "" {
		addr = m.USBHost
	}
	u.app.Preferences().SetString(prefModel, m.ID)
	u.app.Preferences().SetString(prefHost, strings.TrimSpace(u.host.Text))
	u.dev = usbweb.New(addr, m.UploadTypes)
	u.items = nil
	u.list.Refresh()
	u.open([]device.Item{device.Root})
}

func (u *ui) goUp() {
	if len(u.stack) > 1 {
		u.open(u.stack[:len(u.stack)-1])
	}
}

func (u *ui) refresh() {
	if len(u.stack) == 0 {
		u.connect()
		return
	}
	u.open(u.stack)
}

// open carica il contenuto dell'ultima cartella di stack.
func (u *ui) open(stack []device.Item) {
	folder := stack[len(stack)-1]
	var items []device.Item
	u.run("Lettura…", func(ctx context.Context) (string, error) {
		var err error
		items, err = u.dev.List(ctx, folder.ID)
		return "", err
	}, func(ok bool) {
		if !ok {
			return
		}
		u.stack = stack
		u.items = items
		u.sel = -1
		u.getSel.Disable()
		u.list.UnselectAll()
		u.list.Refresh()
		u.list.ScrollToTop()
		var names []string
		for _, it := range stack[1:] {
			names = append(names, it.Name)
		}
		u.pathLbl.SetText("/" + strings.Join(names, "/"))
		u.status.SetText(fmt.Sprintf("%d elementi · trascina qui PDF/EPUB per caricarli", len(items)))
	})
}

// ---- trasferimenti --------------------------------------------------------

func (u *ui) pickUpload() {
	d := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil || rc == nil {
			return
		}
		uri := rc.URI()
		rc.Close()
		u.upload([]fyne.URI{uri})
	}, u.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{".pdf", ".epub"}))
	d.Resize(u.win.Canvas().Size())
	d.Show()
}

func (u *ui) upload(uris []fyne.URI) {
	if len(u.stack) == 0 || len(uris) == 0 {
		return
	}
	folder := u.current()
	u.run("Caricamento…", func(ctx context.Context) (string, error) {
		// File locali (desktop): percorso diretto, supporta anche cartelle trascinate.
		// Altri URI (es. content:// su Android): letti in memoria.
		var paths []string
		var others []fyne.URI
		for _, uri := range uris {
			if uri.Scheme() == "file" {
				paths = append(paths, uri.Path())
			} else {
				others = append(others, uri)
			}
		}
		st, err := transfer.Upload(ctx, u.dev, folder.ID, paths, false, u.log)
		if err != nil {
			return "", err
		}
		for _, uri := range others {
			u.log("↑ " + uri.Name())
			if err := uploadURI(ctx, u.dev, folder.ID, uri); err != nil {
				u.log(fmt.Sprintf("✗ %s: %v", uri.Name(), err))
				st.Failed++
				continue
			}
			st.Done++
		}
		return "Upload: " + st.String(), nil
	}, func(bool) { u.open(u.stack) })
}

func uploadURI(ctx context.Context, dev device.Device, folderID string, uri fyne.URI) error {
	rc, err := storage.Reader(uri)
	if err != nil {
		return err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return err
	}
	return dev.Upload(ctx, folderID, uri.Name(), bytes.NewReader(data), int64(len(data)))
}

func (u *ui) download(it device.Item) {
	if u.dev == nil {
		return
	}
	d := dialog.NewFolderOpen(func(dir fyne.ListableURI, err error) {
		if err != nil || dir == nil {
			return
		}
		if dir.Scheme() != "file" {
			dialog.ShowError(fmt.Errorf("su questo sistema il download in %s non è ancora supportato", dir.Scheme()), u.win)
			return
		}
		out := dir.Path()
		u.app.Preferences().SetString(prefOutDir, out)
		f := device.Format(u.format.Selected)
		u.run("Download…", func(ctx context.Context) (string, error) {
			st, err := transfer.Download(ctx, u.dev, it, f, out, false, u.log)
			return fmt.Sprintf("Download in %s: %s", out, st), err
		}, nil)
	}, u.win)
	if last := u.app.Preferences().String(prefOutDir); last != "" {
		if _, err := os.Stat(last); err == nil {
			if l, err := storage.ListerForURI(storage.NewFileURI(filepath.Clean(last))); err == nil {
				d.SetLocation(l)
			}
		}
	}
	d.Resize(u.win.Canvas().Size())
	d.Show()
}

// ---- esecuzione in background ---------------------------------------------

// run esegue job fuori dal thread UI, mostra l'avanzamento e gestisce errori
// e annullamento. done (opzionale) gira sul thread UI con l'esito.
func (u *ui) run(msg string, job func(ctx context.Context) (string, error), done func(ok bool)) {
	if u.cancel != nil {
		return // un'operazione alla volta
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.cancel = cancel
	u.setBusy(true, msg)

	go func() {
		summary, err := job(ctx)
		cancelled := ctx.Err() != nil
		cancel()
		fyne.Do(func() {
			u.cancel = nil
			u.setBusy(false, summary)
			switch {
			case cancelled:
				u.status.SetText("Operazione annullata")
			case err != nil:
				u.status.SetText("Errore")
				dialog.ShowError(err, u.win)
			}
			if done != nil {
				done(err == nil && !cancelled)
			}
		})
	}()
}

func (u *ui) setBusy(busy bool, msg string) {
	for _, a := range u.actions {
		if busy {
			a.Disable()
		} else {
			a.Enable()
		}
	}
	if busy {
		u.getSel.Disable()
		u.progress.Show()
		u.progress.Start()
		u.cancelB.Show()
	} else {
		if u.sel >= 0 {
			u.getSel.Enable()
		}
		u.progress.Stop()
		u.progress.Hide()
		u.cancelB.Hide()
	}
	if msg != "" {
		u.status.SetText(msg)
	}
}

// log è chiamato dai goroutine di trasferimento.
func (u *ui) log(msg string) {
	fyne.Do(func() {
		u.status.SetText(msg)
	})
}
