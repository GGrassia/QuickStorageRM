# QuickStorageRM

Trasferisci file da e verso un reMarkable (per ora via USB).

## Installazione su macOS (CaskHub o Homebrew)

QuickStorageRM per macOS è distribuito come app `QuickStorageRM.app` tramite il tap Homebrew [GGrassia/homebrew-tap](https://github.com/GGrassia/homebrew-tap). Il cask compila l'app **sul Mac dell'utente** dai sorgenti e la installa in `/Applications`: non serve compilare a mano dal terminale. La compilazione è locale, quindi l'app non ha la quarantena di Gatekeeper e si apre al doppio clic anche senza una firma Developer ID. Viene compilata per l'architettura del Mac: arm64 su Apple Silicon, x86-64 su Intel. La prima installazione richiede qualche minuto perché scarica Go (se manca), le dipendenze di Fyne e la CLI di Fyne.

### Con CaskHub (consigliato per la maggior parte degli utenti)

[CaskHub](https://caskhub.app/) è un'app macOS gratuita e open source che offre un'interfaccia grafica per Homebrew Cask, senza bisogno di usare il terminale. Esegue il vero `brew`, quindi QuickStorageRM resta gestibile anche da riga di comando. Richiede macOS 15.6 o successivo e Homebrew (CaskHub può installarlo guidandoti se manca).

QuickStorageRM è pubblicato in un tap di terze parti, non nel catalogo ufficiale Homebrew: non comparirà in Discover, Top Charts o nelle categorie di CaskHub, ma nella sezione **Taps** dopo aver aggiunto `ggrassia/tap`.

1. Installa CaskHub da <https://caskhub.app/> oppure con:

   ```bash
   brew install --cask caskhub
   ```

2. Apri CaskHub e seleziona **Taps** nella barra laterale. Se la voce non è visibile, attivala in Impostazioni → **Show Taps**.
3. Clicca **+** (**Add Tap**) in alto, oppure **Add Tap** nella schermata vuota.
4. Nel campo incolla il comando completo del pacchetto:

   ```bash
   brew install --cask ggrassia/tap/quickstoragerm
   ```

   CaskHub riconosce il comando, aggiunge il tap `ggrassia/tap` e propone di installare `quickstoragerm` con una finestra "Install quickstoragerm?" che avvisa che il cask viene da `ggrassia/tap`, non da Homebrew, e che installarlo autorizza Homebrew a eseguire il suo codice su questo Mac. In alternativa puoi incollare `ggrassia/tap` (o l'URL `https://github.com/GGrassia/homebrew-tap`), cliccare **Add Tap**, scegliere QuickStorageRM dalla sezione **Taps** e cliccare **Install**: in questo caso compare l'avviso "Trust and install quickstoragerm from ggrassia/tap?".
5. Clicca **Install** per confermare. Da quel momento Homebrew è autorizzato a caricare il cask ed eseguire il suo script di compilazione su questo Mac.
6. Attendi qualche minuto. CaskHub mostra lo stato dell'operazione, ma la compilazione locale può restare a lungo sulla fase di installazione senza messaggi nuovi: è normale. Non chiudere CaskHub durante la compilazione.
   - Se macOS chiede il permesso **App Management**, abilitalo in Impostazioni di Sistema → Privacy e Sicurezza → App Management per CaskHub (o per il Terminale, se usi Homebrew da riga di comando), poi riprova.
   - Se CaskHub segnala che il tap non è affidabile, esegui una volta da Terminale `brew trust ggrassia/tap` e riprova da CaskHub.
   - Se hai già un `QuickStorageRM.app` aperto, chiudilo prima di installare o aggiornare.
7. Al termine `QuickStorageRM.app` è in `/Applications`. La trovi anche in CaskHub sotto **Taps** e **Library → Installed**. Al primo avvio macOS può chiedere di consentire l'accesso ai **dispositivi sulla rete locale**: clicca **Consenti** (oppure abilita QuickStorageRM in Impostazioni di Sistema → Privacy e Sicurezza → Rete locale), altrimenti l'app non riesce a parlare con il tablet.

**Aggiornare e disinstallare con CaskHub**

- CaskHub aggiorna periodicamente i tap e controlla gli aggiornamenti con `brew outdated`. Quando viene pubblicata una nuova versione di QuickStorageRM, l'app compare in **Library → Updates**: clicca **Update** e attendi la nuova compilazione locale. Puoi forzare il controllo dei tap con **Refresh Taps** nella sezione Taps o **Refresh Updates** in Updates.
- Per disinstallare, seleziona QuickStorageRM in **Taps** o **Library → Installed** e scegli **Uninstall**. Se CaskHub propone **Trust and Uninstall**, la conferma serve a completare la disinstallazione.
- CaskHub permette anche di bloccare gli aggiornamenti di un cask (**Pin**) e di gestire i tap di terze parti come qualsiasi altro cask Homebrew.

### Da Terminale con Homebrew

```bash
brew tap ggrassia/tap
brew trust ggrassia/tap          # Homebrew 7 richiede di fidarsi esplicitamente dei tap di terze parti
brew install --cask ggrassia/tap/quickstoragerm
```

Su versioni più vecchie di Homebrew senza il comando `brew trust`, salta quella riga: Homebrew chiede conferma al momento dell'installazione.

```bash
brew update && brew upgrade --cask quickstoragerm      # aggiorna
brew reinstall --cask quickstoragerm                   # ricompila da zero
brew uninstall --cask quickstoragerm                   # disinstalla
```

Maggiori dettagli su trust, permessi, aggiornamenti e disinstallazione sono nel [README del tap](https://github.com/GGrassia/homebrew-tap).

Se macOS chiede il permesso **Rete locale** al primo avvio di `QuickStorageRM.app`, consentilo: è necessario per raggiungere il tablet su `10.11.99.1`.

## Preparazione del tablet
1. Collega il reMarkable via USB e sbloccalo.
2. Impostazioni → Archiviazione → attiva **USB web interface**.
3. Verifica: http://10.11.99.1 deve aprirsi nel browser.

## Compilazione
```
.\build.ps1              # Windows: CLI + GUI (la GUI usa CGO, con zig come compilatore C)
./build_macos.sh         # macOS: CLI + GUI + QuickStorageRM.app
./build_linux.sh         # Linux/WSL: CLI + GUI + QuickStorageRM-<arch>.AppImage
```
Su macOS/Linux basta il compilatore C di sistema: `go build ./cmd/quickstoragerm-gui`.

## GUI (`quickstoragerm-gui`)
- Tocca una cartella per aprirla, tocca un documento per selezionarlo.
- **Carica file…** o trascina PDF/EPUB (anche cartelle) sulla finestra → vanno nella cartella corrente.
- **Scarica selezionato** / **Scarica cartella** (ricorsivo) in PDF o rmdoc; i file già aggiornati vengono saltati.
- Modello, indirizzo, formato e ultima cartella di download vengono ricordati.

## CLI (`quickstoragerm`)
```

quickstoragerm ls -l -r                     # tutto l'albero
quickstoragerm get -o .\backup /            # backup completo in PDF (salta i file già aggiornati)
quickstoragerm get -f rmdoc /Note           # formato nativo (firmware recenti)
quickstoragerm put -to /Libri *.pdf *.epub  # upload (la cartella deve esistere)
```
Opzioni globali: `-model rm1|rm2|rmpp|rmppm`, `-host <ip>` (oppure `QSRM_MODEL`, `QSRM_HOST`).

## Struttura
- `device/` — modello astratto (`Device`, `Item`, `Resolve`, `Walk`) e tabella dei modelli.
- `transport/usbweb/` — implementazione tramite USB web interface.
- `transfer/` — logica comune di download/upload (salto aggiornati, scritture atomiche, duplicati).
- `cmd/quickstoragerm/` — CLI.
- `cmd/quickstoragerm-gui/` — GUI Fyne (desktop e mobile).

Un nuovo trasporto (es. SSH/Wi-Fi) = un nuovo package che implementa `device.Device`.
Il core è solo libreria standard, quindi è riusabile da una GUI Fyne o con `gomobile bind`.

## Limiti della USB web interface
- Upload solo PDF ed EPUB; non si possono creare cartelle.
- Nessuna cancellazione o rinomina.

## Licenza
QuickStorageRM è rilasciato sotto licenza MIT. Vedi il file [LICENSE](LICENSE).
