# rmsync

Trasferisci file da e verso un reMarkable (per ora via USB).

## Preparazione del tablet
1. Collega il reMarkable via USB e sbloccalo.
2. Impostazioni → Archiviazione → attiva **USB web interface**.
3. Verifica: http://10.11.99.1 deve aprirsi nel browser.

## Compilazione
```
.\build.ps1        # Windows: CLI + GUI (la GUI usa CGO, con zig come compilatore C)
```
Su macOS/Linux basta il compilatore C di sistema: `go build ./cmd/rmsync-gui`.

## GUI (`rmsync-gui`)
- Tocca una cartella per aprirla, tocca un documento per selezionarlo.
- **Carica file…** o trascina PDF/EPUB (anche cartelle) sulla finestra → vanno nella cartella corrente.
- **Scarica selezionato** / **Scarica cartella** (ricorsivo) in PDF o rmdoc; i file già aggiornati vengono saltati.
- Modello, indirizzo, formato e ultima cartella di download vengono ricordati.

## CLI (`rmsync`)
```

rmsync ls -l -r                    # tutto l'albero
rmsync get -o .\backup /           # backup completo in PDF (salta i file già aggiornati)
rmsync get -f rmdoc /Note          # formato nativo (firmware recenti)
rmsync put -to /Libri *.pdf *.epub # upload (la cartella deve esistere)
```
Opzioni globali: `-model rm1|rm2|rmpp|rmppm`, `-host <ip>` (oppure `RMSYNC_MODEL`, `RMSYNC_HOST`).

## Struttura
- `device/` — modello astratto (`Device`, `Item`, `Resolve`, `Walk`) e tabella dei modelli.
- `transport/usbweb/` — implementazione tramite USB web interface.
- `transfer/` — logica comune di download/upload (salto aggiornati, scritture atomiche, duplicati).
- `cmd/rmsync/` — CLI.
- `cmd/rmsync-gui/` — GUI Fyne (desktop e mobile).

Un nuovo trasporto (es. SSH/Wi-Fi) = un nuovo package che implementa `device.Device`.
Il core è solo libreria standard, quindi è riusabile da una GUI Fyne o con `gomobile bind`.

## Limiti della USB web interface
- Upload solo PDF ed EPUB; non si possono creare cartelle.
- Nessuna cancellazione o rinomina.
