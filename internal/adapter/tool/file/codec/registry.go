package codec

import (
	"numen/internal/core/document"
)

type registry struct {
	codecs map[string]document.Codec
}

// NewDefault returns the default document codec registry.
func NewDefault() document.Registry {
	text := textCodec{}
	return &registry{codecs: map[string]document.Codec{
		"txt":  text,
		"md":   text,
		"csv":  text,
		"json": text,
		"docx": docxCodec{},
		"xlsx": xlsxCodec{},
	}}
}

func (r *registry) Codec(format string) (document.Codec, bool) {
	c, ok := r.codecs[string(document.ParseFormat(format))]
	return c, ok
}
