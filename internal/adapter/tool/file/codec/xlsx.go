package codec

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"numen/internal/core/document"
)

type xlsxCodec struct{}

func (xlsxCodec) Supports(format string) bool {
	return document.ParseFormat(format) == document.FormatXLSX
}

func (xlsxCodec) Decode(format string, data []byte) (document.ReadResult, error) {
	if !(xlsxCodec{}).Supports(format) {
		return document.ReadResult{}, document.ErrUnsupported
	}
	wb, err := readXlsxWorkbook(data)
	if err != nil {
		return document.ReadResult{}, err
	}
	return document.ReadResult{Format: document.FormatXLSX, Workbook: &wb}, nil
}

func (xlsxCodec) Encode(format string, content string) ([]byte, error) {
	if !(xlsxCodec{}).Supports(format) {
		return nil, document.ErrUnsupported
	}
	var wb document.Workbook
	if err := json.Unmarshal([]byte(content), &wb); err != nil {
		return nil, fmt.Errorf("xlsx content must be workbook JSON: %w", err)
	}
	return writeXlsxWorkbook(wb)
}

type xlsxWorkbook struct {
	Sheets []xlsxSheetRef `xml:"sheets>sheet"`
}

type xlsxSheetRef struct {
	Name string `xml:"name,attr"`
	RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
}

type xlsxRelationships struct {
	Rels []xlsxRelationship `xml:"Relationship"`
}

type xlsxRelationship struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
}

type xlsxWorksheet struct {
	SheetData xlsxSheetData `xml:"sheetData"`
}

type xlsxSheetData struct {
	Rows []xlsxRow `xml:"row"`
}

type xlsxRow struct {
	R     int        `xml:"r,attr"`
	Cells []xlsxCell `xml:"c"`
}

type xlsxCell struct {
	Ref    string      `xml:"r,attr"`
	Type   string      `xml:"t,attr"`
	Value  string      `xml:"v"`
	Inline *xlsxInline `xml:"is"`
}

type xlsxInline struct {
	Text string `xml:"t"`
}

type xlsxSharedStrings struct {
	Items []xlsxSharedString `xml:"si"`
}

type xlsxSharedString struct {
	Text string `xml:"t"`
}

func readXlsxWorkbook(data []byte) (document.Workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return document.Workbook{}, fmt.Errorf("xlsx is not a valid zip archive: %w", err)
	}
	file := func(name string) ([]byte, error) {
		for _, f := range zr.File {
			if strings.EqualFold(strings.TrimPrefix(f.Name, "/"), name) {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, fmt.Errorf("xlsx missing %s", name)
	}

	workbookData, err := file("xl/workbook.xml")
	if err != nil {
		return document.Workbook{}, err
	}
	var workbook xlsxWorkbook
	if err := xml.Unmarshal(workbookData, &workbook); err != nil {
		return document.Workbook{}, fmt.Errorf("xlsx workbook parse failed: %w", err)
	}

	relsData, err := file("xl/_rels/workbook.xml.rels")
	if err != nil {
		return document.Workbook{}, err
	}
	var rels xlsxRelationships
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return document.Workbook{}, fmt.Errorf("xlsx workbook rels parse failed: %w", err)
	}
	relTargets := map[string]string{}
	for _, r := range rels.Rels {
		relTargets[r.ID] = r.Target
	}

	shared := map[int]string{}
	if sharedData, err := file("xl/sharedStrings.xml"); err == nil {
		var ss xlsxSharedStrings
		if err := xml.Unmarshal(sharedData, &ss); err != nil {
			return document.Workbook{}, fmt.Errorf("xlsx shared strings parse failed: %w", err)
		}
		for i, item := range ss.Items {
			shared[i] = item.Text
		}
	}

	var sheets []document.Sheet
	for _, ref := range workbook.Sheets {
		target, ok := relTargets[ref.RID]
		if !ok || target == "" {
			return document.Workbook{}, fmt.Errorf("xlsx sheet %q missing worksheet relationship", ref.Name)
		}
		sheetPath := path.Join("xl", target)
		sheetData, err := file(sheetPath)
		if err != nil {
			return document.Workbook{}, err
		}
		var ws xlsxWorksheet
		if err := xml.Unmarshal(sheetData, &ws); err != nil {
			return document.Workbook{}, fmt.Errorf("xlsx sheet %q parse failed: %w", ref.Name, err)
		}
		sheet := document.Sheet{Name: ref.Name}
		maxRow := len(ws.SheetData.Rows)
		grid := make([][]string, maxRow)
		maxCol := 0
		for i, row := range ws.SheetData.Rows {
			rowIdx := i
			if row.R > 0 {
				rowIdx = row.R - 1
			}
			if rowIdx >= len(grid) {
				ext := make([][]string, rowIdx+1)
				copy(ext, grid)
				grid = ext
			}
			for _, cell := range row.Cells {
				col, cerr := cellColumn(cell.Ref)
				if cerr != nil {
					col = len(grid[rowIdx])
				}
				for len(grid[rowIdx]) <= col {
					grid[rowIdx] = append(grid[rowIdx], "")
				}
				grid[rowIdx][col] = cellValue(cell, shared)
				if col > maxCol {
					maxCol = col
				}
			}
		}
		rows := make([][]string, 0, len(grid))
		for _, row := range grid {
			if row == nil {
				row = []string{}
			}
			for len(row) <= maxCol {
				row = append(row, "")
			}
			rows = append(rows, row)
		}
		sheet.Rows = rows
		if len(rows) > 0 {
			sheet.Headers = append([]string(nil), rows[0]...)
		}
		sheets = append(sheets, sheet)
	}
	if len(sheets) == 0 {
		return document.Workbook{}, fmt.Errorf("xlsx workbook has no sheets")
	}
	return document.Workbook{Sheets: sheets}, nil
}

func cellValue(cell xlsxCell, shared map[int]string) string {
	switch cell.Type {
	case "inlineStr":
		if cell.Inline != nil {
			return cell.Inline.Text
		}
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(cell.Value))
		if err == nil {
			return shared[idx]
		}
	case "b":
		if strings.EqualFold(cell.Value, "1") || strings.EqualFold(cell.Value, "true") {
			return "TRUE"
		}
		return "FALSE"
	}
	return cell.Value
}

func cellColumn(ref string) (int, error) {
	letters := ""
	for _, r := range ref {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			letters += string(r)
		} else {
			break
		}
	}
	if letters == "" {
		return 0, fmt.Errorf("missing cell column")
	}
	col := 0
	for _, r := range strings.ToUpper(letters) {
		col = col*26 + int(r-'A'+1)
	}
	return col - 1, nil
}

func columnName(index int) string {
	index++
	var b strings.Builder
	for index > 0 {
		index--
		b.WriteByte(byte('A' + index%26))
		index /= 26
	}
	runes := []rune(b.String())
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

func writeXlsxWorkbook(wb document.Workbook) ([]byte, error) {
	if len(wb.Sheets) == 0 {
		return nil, fmt.Errorf("xlsx workbook requires at least one sheet")
	}
	entries := map[string]string{}
	contentTypes := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
`
	var workbookXML strings.Builder
	workbookXML.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	var relsXML strings.Builder
	relsXML.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, sheet := range wb.Sheets {
		name := sheet.Name
		if name == "" {
			name = fmt.Sprintf("Sheet%d", i+1)
		}
		sheetFile := fmt.Sprintf("worksheets/sheet%d.xml", i+1)
		relID := fmt.Sprintf("rId%d", i+1)
		workbookXML.WriteString(fmt.Sprintf(`<sheet name="%s" sheetId="%d" r:id="%s"/>`, xmlEscape(name), i+1, relID))
		relsXML.WriteString(fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="%s"/>`, relID, sheetFile))
		contentTypes += fmt.Sprintf(`<Override PartName="/xl/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, sheetFile)
		entries["xl/"+sheetFile] = worksheetXML(sheet)
	}
	workbookXML.WriteString(`</sheets></workbook>`)
	relsXML.WriteString(`<Relationship Id="rIdS" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`)
	contentTypes += `<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`

	entries["[Content_Types].xml"] = contentTypes
	entries["_rels/.rels"] = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`
	entries["xl/workbook.xml"] = workbookXML.String()
	entries["xl/_rels/workbook.xml.rels"] = relsXML.String()
	entries["xl/styles.xml"] = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, content); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func worksheetXML(sheet document.Sheet) string {
	rows := sheet.Rows
	if len(rows) == 0 && len(sheet.Headers) > 0 {
		rows = [][]string{sheet.Headers}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for i, row := range rows {
		b.WriteString(fmt.Sprintf(`<row r="%d">`, i+1))
		for j, cell := range row {
			ref := columnName(j) + fmt.Sprintf("%d", i+1)
			if isNumericCell(cell) {
				b.WriteString(fmt.Sprintf(`<c r="%s"><v>%s</v></c>`, ref, xmlEscape(cell)))
			} else {
				b.WriteString(fmt.Sprintf(`<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, xmlEscape(cell)))
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String()
}

var numericCellRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func isNumericCell(v string) bool {
	return numericCellRe.MatchString(strings.TrimSpace(v))
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
