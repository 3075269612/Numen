package codec_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"numen/internal/adapter/tool/file/codec"
)

func TestXlsxDecodesFixture(t *testing.T) {
	data, err := os.ReadFile("../../../../../testdata/documents/sample.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	c := codec.NewDefault()
	xc, _ := c.Codec("xlsx")
	res, err := xc.Decode("xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	if res.Workbook == nil || len(res.Workbook.Sheets) != 2 {
		t.Fatalf("unexpected workbook: %+v", res.Workbook)
	}
	if res.Workbook.Sheets[0].Name != "Sheet1" || res.Workbook.Sheets[0].Rows[1][1] != "1" {
		t.Fatalf("unexpected sheet1: %+v", res.Workbook.Sheets[0])
	}
	if res.Workbook.Sheets[1].Rows[1][0] != "untouched" {
		t.Fatalf("unexpected sheet2: %+v", res.Workbook.Sheets[1])
	}
}

func TestXlsxRoundTripPreservesOtherSheets(t *testing.T) {
	data, err := os.ReadFile("../../../../../testdata/documents/sample.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	c := codec.NewDefault()
	xc, _ := c.Codec("xlsx")
	res, err := xc.Decode("xlsx", data)
	if err != nil {
		t.Fatal(err)
	}
	res.Workbook.Sheets[0].Rows = [][]string{
		{"Name", "Value"},
		{"gamma", "3"},
	}
	res.Workbook.Sheets[0].Headers = res.Workbook.Sheets[0].Rows[0]
	content := mustJSON(t, res.Workbook)
	encoded, err := xc.Encode("xlsx", content)
	if err != nil {
		t.Fatal(err)
	}
	again, err := xc.Decode("xlsx", encoded)
	if err != nil {
		t.Fatal(err)
	}
	if again.Workbook.Sheets[0].Rows[1][0] != "gamma" || again.Workbook.Sheets[0].Rows[1][1] != "3" {
		t.Fatalf("sheet1 not updated: %+v", again.Workbook.Sheets[0].Rows)
	}
	if !reflect.DeepEqual(again.Workbook.Sheets[1].Rows, res.Workbook.Sheets[1].Rows) {
		t.Fatalf("sheet2 changed: %+v", again.Workbook.Sheets[1].Rows)
	}
}

func TestXlsxRejectsInvalidWorkbookJSON(t *testing.T) {
	c := codec.NewDefault()
	xc, _ := c.Codec("xlsx")
	if _, err := xc.Encode("xlsx", `{"sheets":[`); err == nil {
		t.Fatal("invalid workbook json should fail")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
