package document_test

import (
	"encoding/json"
	"strings"
	"testing"

	"numen/internal/core/document"
)

func TestParseFormatNormalizes(t *testing.T) {
	cases := map[string]document.Format{
		"DOCX":  document.FormatDOCX,
		".XLSX": document.FormatXLSX,
		"csv":   document.FormatCSV,
	}
	for in, want := range cases {
		if got := document.ParseFormat(in); got != want {
			t.Fatalf("ParseFormat(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWorkbookJSONShape(t *testing.T) {
	wb := document.Workbook{
		Sheets: []document.Sheet{{
			Name: "Sheet1", Headers: []string{"A"}, Rows: [][]string{{"1"}},
		}},
	}
	data, err := json.Marshal(wb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"sheets"`) || !strings.Contains(string(data), `"headers"`) {
		t.Fatalf("workbook JSON missing fields: %s", data)
	}
}
