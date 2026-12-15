# Diario di sviluppo — rmsync

## Obiettivo
App in Go per trasferire file da e verso il reMarkable 2. In seguito anche gli altri modelli,
mantenendo il codice facile da gestire. Ordine: prima via cavo USB, poi Wi-Fi.
Target finale: desktop e mobile (iOS/Android).

## Stato al 2026-12-15

### Fatto
- **Core** (`device/`): interfaccia `Device` (List/Download/Upload) indipendente dal trasporto;
  `Resolve` (percorso → elemento), `Walk` (visita ricorsiva), tabella modelli (rm1, rm2, rmpp, rmppm).
- **Trasporto USB** (`transport/usbweb/`): client della USB web interface (http://10.11.99.1).
  - Elenco: `GET /documents/{id}`, con fallback a `POST` per i firmware vecchi.
  - Download: `/download/{id}/pdf`, con fallback a `/placeholder`; `/download/{id}/rmdoc`.
  - Upload: `POST /upload` multipart (campo `file`) nella "cartella corrente", che si imposta
    elencandola. Il corpo multipart ha Content-Length esplicita (niente chunked); le operazioni sono serializzate con un mutex.
  - Gli endpoint vengono dalla documentazione della community, **non sono ancora verificati su un tablet vero**.
- **Logica comune** (`transfer/`): download ricorsivo, salto dei file già aggiornati (in base alla data di modifica),
  scrittura atomica (file temporaneo + rename), nomi file resi sicuri per Windows, upload che salta i duplicati.
- **CLI** (`cmd/rmsync`): `ls [-l] [-r]`, `get [-f pdf|rmdoc] [-o dir] [-force]`, `put [-to dir] [-force]`, `models`.
- **GUI** Fyne 2.8 (`cmd/rmsync-gui`): navigazione a tocco, upload da dialog o drag & drop,
  download del documento selezionato o della cartella, avanzamento, Annulla, preferenze salvate.
- **Test**: client USB contro un server finto; GUI con il renderer di test di Fyne
  (`RMSYNC_SHOT=<dir>` salva gli screenshot PNG). Tutti verdi.
- Repo git locale inizializzato con il primo commit. **Nessun remote, niente push.**

### Bug trovati e corretti
- GUI: `run()` chiamava `cancel()` prima di leggere `ctx.Err()`, quindi ogni operazione risultava "annullata".
- GUI: la colonna dei dettagli a destra veniva tagliata; risolto con `c.Refresh()` nell'update della riga.

### Problema aperto: il tablet non risponde via HTTP
Diagnosi sulla macchina Windows di lavoro:
- La scheda "IBM USB Remote NDIS Network Device" è attiva, con IP del PC **10.11.99.6** → il collegamento USB funziona.
- Ping a 10.11.99.1 **ok**, porta **22 (SSH) aperta**, porta **80 chiusa**.
- Quindi probabilmente la **USB web interface è disattivata**: va attivata in Impostazioni → Archiviazione,
  e si spegne a ogni scollegamento del cavo o blocco del tablet.
- Da escludere comunque, su un PC aziendale: firewall o endpoint protection (c'è un client Fortinet) che blocca la porta 80.
- Verifica rapida: aprire http://10.11.99.1 nel browser, oppure
  `Test-NetConnection 10.11.99.1 -Port 80`.
- Nota utile: SSH via USB è già raggiungibile, quindi il trasporto SSH si può sviluppare e provare anche via cavo.

## Setup su una nuova macchina
1. Go ≥ 1.22 (qui era 1.27.5, installato con `winget install GoLang.Go`).
2. Per la GUI serve CGO con un compilatore C: su Windows `zig` (lo usa `build.ps1`) oppure MinGW;
   su macOS servono gli Xcode Command Line Tools; su Linux gcc più le librerie GL e X11 (vedi la documentazione di Fyne).
3. `go test ./...` e poi `.\build.ps1` (oppure `go build ./cmd/rmsync ./cmd/rmsync-gui`).
4. Per portare il codice: copiare la cartella (gli `.exe` sono esclusi da git) oppure pushare su GitHub.

## Decisioni ancora aperte
- Push su GitHub: repo pubblico o privato; creazione con `gh` (non installato) o dal web.
- Rinominare il modulo da `rmsync` a `github.com/<utente>/rmsync`.
- Wi-Fi: SSH (consigliato: locale e completo) oppure cloud reMarkable.

## Prossimi passi
1. Attivare la USB web interface e provare `rmsync ls -l` e la GUI sul tablet vero; correggere gli endpoint se serve.
2. Trasporto SSH/SFTP (`transport/ssh`): elenco da `/home/root/.local/share/remarkable/xochitl/*.metadata`,
   upload creando i file `.metadata`/`.content` e riavviando `xochitl`; permette anche di creare e cancellare cartelle.
3. Mobile: download tramite URI di Fyne (oggi sui sistemi non desktop la GUI mostra un errore), packaging con `fyne package`.
