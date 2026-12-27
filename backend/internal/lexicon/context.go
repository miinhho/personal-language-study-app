package lexicon

// UsageContext supplements an exact sense without exposing any learning history.
type UsageContext struct {
	Target        Sense   `json:"target"`
	RegisterNote  string  `json:"registerNote,omitempty"`
	SynsetExample string  `json:"synsetExample,omitempty"`
	Neighbors     []Sense `json:"neighbors"`
}
