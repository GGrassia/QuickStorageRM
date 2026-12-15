package device

// Model descrive un modello di reMarkable e le sue particolarità.
// Per supportare un nuovo modello basta aggiungere una riga qui.
type Model struct {
	ID      string
	Name    string
	USBHost string // indirizzo della USB web interface
	// UploadTypes sono le estensioni accettate dall'upload via USB web.
	UploadTypes []string
	// Note per la connessione Wi-Fi/SSH (usate dal futuro trasporto SSH).
	SSHNotes string
}

const DefaultUSBHost = "10.11.99.1"

var Models = []Model{
	{ID: "rm1", Name: "reMarkable 1", USBHost: DefaultUSBHost, UploadTypes: []string{".pdf", ".epub"},
		SSHNotes: "root, password in Impostazioni > Aiuto > Copyright e licenze"},
	{ID: "rm2", Name: "reMarkable 2", USBHost: DefaultUSBHost, UploadTypes: []string{".pdf", ".epub"},
		SSHNotes: "root, password in Impostazioni > Aiuto > Copyright e licenze"},
	{ID: "rmpp", Name: "reMarkable Paper Pro", USBHost: DefaultUSBHost, UploadTypes: []string{".pdf", ".epub"},
		SSHNotes: "richiede la modalità sviluppatore (comporta reset di fabbrica)"},
	{ID: "rmppm", Name: "reMarkable Paper Pro Move", USBHost: DefaultUSBHost, UploadTypes: []string{".pdf", ".epub"},
		SSHNotes: "richiede la modalità sviluppatore (comporta reset di fabbrica)"},
}

// LookupModel restituisce il modello con l'ID dato (default: rm2).
func LookupModel(id string) (Model, bool) {
	for _, m := range Models {
		if m.ID == id {
			return m, true
		}
	}
	return Models[1], false
}
