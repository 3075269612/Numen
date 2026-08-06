package codec_test

import (
	"testing"

	"numen/internal/adapter/tool/file/codec"
)

func TestDefaultRegistryResolvesAllFormats(t *testing.T) {
	reg := codec.NewDefault()
	for _, f := range []string{"txt", "md", "csv", "json", "docx", "xlsx"} {
		if _, ok := reg.Codec(f); !ok {
			t.Fatalf("missing codec for %s", f)
		}
	}
	if _, ok := reg.Codec("pdf"); ok {
		t.Fatal("pdf should not resolve")
	}
}

func TestTextCodecRejectsInvalidJSONAndCSV(t *testing.T) {
	reg := codec.NewDefault()
	c, _ := reg.Codec("json")
	if _, err := c.Encode("json", "{bad"); err == nil {
		t.Fatal("invalid json should fail")
	}
	csvCodec, _ := reg.Codec("csv")
	if _, err := csvCodec.Encode("csv", "\"unterminated"); err == nil {
		t.Fatal("invalid csv should fail")
	}
}
