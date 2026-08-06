package codec_test

import (
	"os"
	"strings"
	"testing"

	"numen/internal/adapter/tool/file/codec"
)

func TestDocxRoundTrip(t *testing.T) {
	c := codec.NewDefault()
	docCodec, _ := c.Codec("docx")
	md := "# Numen Title\n\nHello document round trip.\n\n| Name | Value |\n|---|---|\n| alpha | 1 |\n"
	data, err := docCodec.Encode("docx", md)
	if err != nil {
		t.Fatal(err)
	}
	res, err := docCodec.Decode("docx", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# Numen Title", "Hello document round trip", "Name", "Value", "alpha"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("docx markdown missing %q: %s", want, res.Content)
		}
	}
}

func TestDocxDecodesFixture(t *testing.T) {
	data, err := os.ReadFile("../../../../../testdata/documents/sample.docx")
	if err != nil {
		t.Fatal(err)
	}
	c := codec.NewDefault()
	docCodec, _ := c.Codec("docx")
	res, err := docCodec.Decode("docx", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Numen Report", "Section A", "Hello document round trip", "alpha"} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("fixture markdown missing %q: %s", want, res.Content)
		}
	}
}

func TestDocxRejectsCorruptZip(t *testing.T) {
	data, err := os.ReadFile("../../../../../testdata/documents/bad.docx")
	if err != nil {
		t.Fatal(err)
	}
	c := codec.NewDefault()
	docCodec, _ := c.Codec("docx")
	if _, err := docCodec.Decode("docx", data); err == nil {
		t.Fatal("corrupt docx should fail")
	}
}
