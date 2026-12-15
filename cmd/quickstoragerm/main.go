// quickstoragerm: trasferisci file da e verso un reMarkable.
//
//	quickstoragerm ls [-l] [-r] [percorso]
//	quickstoragerm get [-f pdf|rmdoc] [-o dir] [-force] <percorso>...
//	quickstoragerm put [-to /cartella] [-force] <file|dir>...
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"text/tabwriter"

	"github.com/GGrassia/QuickStorageRM/device"
	"github.com/GGrassia/QuickStorageRM/transfer"
	"github.com/GGrassia/QuickStorageRM/transport/usbweb"
)

func main() {
	modelID := flag.String("model", envOr("QSRM_MODEL", "rm2"), "modello: rm1, rm2, rmpp, rmppm")
	host := flag.String("host", os.Getenv("QSRM_HOST"), "indirizzo del tablet (default: quello USB del modello)")
	flag.Usage = usage
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}

	model, ok := device.LookupModel(*modelID)
	if !ok {
		fatal(fmt.Errorf("modello sconosciuto %q", *modelID))
	}
	addr := model.USBHost
	if *host != "" {
		addr = *host
	}
	dev := usbweb.New(addr, model.UploadTypes)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	var err error
	switch args[0] {
	case "ls":
		err = cmdLs(ctx, dev, args[1:])
	case "get":
		err = cmdGet(ctx, dev, args[1:])
	case "put":
		err = cmdPut(ctx, dev, args[1:])
	case "models":
		for _, m := range device.Models {
			fmt.Printf("%-6s %s\n", m.ID, m.Name)
		}
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fatal(err)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `quickstoragerm - trasferisci file da/verso il reMarkable

Uso:
  quickstoragerm [-model rm2] [-host 10.11.99.1] <comando> [opzioni]

Comandi:
  ls  [-l] [-r] [percorso]                 elenca documenti e cartelle
  get [-f pdf|rmdoc] [-o dir] [-force] <percorso>...
                                           scarica documenti o intere cartelle
  put [-to /cartella] [-force] <file|dir>...
                                           carica PDF/EPUB (le cartelle locali: solo i file al primo livello)
  models                                   modelli supportati

Esempi:
  quickstoragerm ls -r
  quickstoragerm get -o ./backup /
  quickstoragerm put -to /Libri *.epub
`)
}

func printLog(msg string) { fmt.Println(msg) }

// ---- ls -------------------------------------------------------------------

func cmdLs(ctx context.Context, dev device.Device, args []string) error {
	fs := flag.NewFlagSet("ls", flag.ExitOnError)
	long := fs.Bool("l", false, "dettagli (tipo, pagine, dimensione, modifica)")
	rec := fs.Bool("r", false, "ricorsivo")
	fs.Parse(args)

	target, err := device.Resolve(ctx, dev, fs.Arg(0))
	if err != nil {
		return err
	}
	if !target.IsFolder {
		printItems([]named{{target.Name, target}}, *long)
		return nil
	}

	var rows []named
	if *rec {
		err = device.Walk(ctx, dev, target, func(rel string, it device.Item) error {
			rows = append(rows, named{rel, it})
			return nil
		})
	} else {
		var items []device.Item
		items, err = dev.List(ctx, target.ID)
		for _, it := range items {
			rows = append(rows, named{it.Name, it})
		}
	}
	if err != nil {
		return err
	}
	printItems(rows, *long)
	return nil
}

type named struct {
	path string
	it   device.Item
}

func printItems(rows []named, long bool) {
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	defer tw.Flush()
	for _, r := range rows {
		name := r.path
		if r.it.IsFolder {
			name += "/"
		}
		if !long {
			fmt.Fprintln(tw, name)
			continue
		}
		kind, pages, size, mod := "dir", "", "", ""
		if !r.it.IsFolder {
			kind = r.it.FileType
			if r.it.Pages > 0 { // non tutti i firmware lo forniscono
				pages = fmt.Sprintf("%dp", r.it.Pages)
			}
			size = device.HumanSize(r.it.Size)
		}
		if !r.it.Modified.IsZero() {
			mod = r.it.Modified.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", kind, pages, size, mod, name)
	}
}

// ---- get ------------------------------------------------------------------

func cmdGet(ctx context.Context, dev device.Device, args []string) error {
	fs := flag.NewFlagSet("get", flag.ExitOnError)
	format := fs.String("f", "pdf", "formato: pdf | rmdoc")
	out := fs.String("o", ".", "cartella di destinazione")
	force := fs.Bool("force", false, "riscarica anche i file già aggiornati")
	fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("get: indica almeno un percorso (\"/\" per tutto)")
	}

	var total transfer.Stats
	for _, p := range fs.Args() {
		it, err := device.Resolve(ctx, dev, p)
		if err != nil {
			return err
		}
		st, err := transfer.Download(ctx, dev, it, device.Format(*format), *out, *force, printLog)
		total = add(total, st)
		if err != nil {
			return err
		}
	}
	fmt.Println(total)
	if total.Failed > 0 {
		return fmt.Errorf("%d download falliti", total.Failed)
	}
	return nil
}

// ---- put ------------------------------------------------------------------

func cmdPut(ctx context.Context, dev device.Device, args []string) error {
	fs := flag.NewFlagSet("put", flag.ExitOnError)
	to := fs.String("to", "/", "cartella di destinazione sul tablet (deve esistere)")
	force := fs.Bool("force", false, "carica anche se esiste già un documento con lo stesso nome")
	fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("put: indica almeno un file")
	}

	folder, err := device.Resolve(ctx, dev, *to)
	if err != nil {
		return err
	}
	if !folder.IsFolder {
		return fmt.Errorf("%s non è una cartella", *to)
	}
	st, err := transfer.Upload(ctx, dev, folder.ID, fs.Args(), *force, printLog)
	if err != nil {
		return err
	}
	fmt.Println(st)
	if st.Failed > 0 {
		return fmt.Errorf("%d upload falliti", st.Failed)
	}
	return nil
}

// ---- util -----------------------------------------------------------------

func add(a, b transfer.Stats) transfer.Stats {
	return transfer.Stats{Done: a.Done + b.Done, Skipped: a.Skipped + b.Skipped, Failed: a.Failed + b.Failed}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "errore:", err)
	os.Exit(1)
}
