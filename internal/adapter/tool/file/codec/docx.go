package codec

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"

	"numen/internal/core/document"
)

type docxCodec struct{}

func (docxCodec) Supports(format string) bool {
	return document.ParseFormat(format) == document.FormatDOCX
}

func (docxCodec) Decode(format string, data []byte) (document.ReadResult, error) {
	if !(docxCodec{}).Supports(format) {
		return document.ReadResult{}, document.ErrUnsupported
	}
	blocks, err := readDocxBlocks(data)
	if err != nil {
		return document.ReadResult{}, err
	}
	return document.ReadResult{Format: document.FormatDOCX, Content: docxBlocksToMarkdown(blocks)}, nil
}

func (docxCodec) Encode(format string, content string) ([]byte, error) {
	if !(docxCodec{}).Supports(format) {
		return nil, document.ErrUnsupported
	}
	return writeDocx(content)
}

type docxBlock struct {
	Paragraph *docxParagraph
	Table     *docxTable
}

type docxParagraph struct {
	Style *docxStyle `xml:"pPr>pStyle"`
	Runs  []docxRun  `xml:"r"`
}

type docxStyle struct {
	Val string `xml:"val,attr"`
}

type docxRun struct {
	Text   []docxText `xml:"t"`
	Tabs   []xml.Name `xml:"tab"`
	Breaks []xml.Name `xml:"br"`
}

type docxText struct {
	Text string `xml:",chardata"`
}

type docxTable struct {
	Rows []docxTableRow `xml:"tr"`
}

type docxTableRow struct {
	Cells []docxTableCell `xml:"tc"`
}

type docxTableCell struct {
	Paragraphs []docxParagraph `xml:"p"`
}

func readDocxBlocks(data []byte) ([]docxBlock, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("docx is not a valid zip archive: %w", err)
	}
	var docXML []byte
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, "word/document.xml") {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			docXML, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			break
		}
	}
	if len(docXML) == 0 {
		return nil, fmt.Errorf("docx missing word/document.xml")
	}
	dec := xml.NewDecoder(bytes.NewReader(docXML))
	var blocks []docxBlock
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("docx xml parse failed: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "p":
			var p docxParagraph
			if err := dec.DecodeElement(&p, &se); err != nil {
				return nil, fmt.Errorf("docx paragraph parse failed: %w", err)
			}
			blocks = append(blocks, docxBlock{Paragraph: &p})
		case "tbl":
			var tbl docxTable
			if err := dec.DecodeElement(&tbl, &se); err != nil {
				return nil, fmt.Errorf("docx table parse failed: %w", err)
			}
			blocks = append(blocks, docxBlock{Table: &tbl})
		}
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("docx body is empty")
	}
	return blocks, nil
}

func docxBlocksToMarkdown(blocks []docxBlock) string {
	var b strings.Builder
	for _, block := range blocks {
		if block.Paragraph != nil {
			text := paragraphText(*block.Paragraph)
			level := headingLevel(block.Paragraph.Style)
			if level > 0 {
				b.WriteString(strings.Repeat("#", level))
				b.WriteString(" ")
				b.WriteString(text)
			} else if text != "" {
				b.WriteString(text)
			}
			b.WriteString("\n\n")
		}
		if block.Table != nil {
			writeDocxTableMarkdown(&b, *block.Table)
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func paragraphText(p docxParagraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		for _, t := range r.Text {
			b.WriteString(t.Text)
		}
		b.WriteString(strings.Repeat("\t", len(r.Tabs)))
		b.WriteString(strings.Repeat("\n", len(r.Breaks)))
	}
	return strings.TrimSpace(b.String())
}

func headingLevel(s *docxStyle) int {
	if s == nil {
		return 0
	}
	v := strings.ToLower(s.Val)
	for i := 1; i <= 6; i++ {
		if v == fmt.Sprintf("heading%d", i) {
			return i
		}
	}
	if v == "title" {
		return 1
	}
	return 0
}

func writeDocxTableMarkdown(b *strings.Builder, tbl docxTable) {
	if len(tbl.Rows) == 0 {
		return
	}
	writeRow := func(row docxTableRow) {
		cells := make([]string, 0, len(row.Cells))
		for _, c := range row.Cells {
			var cell strings.Builder
			for _, p := range c.Paragraphs {
				cell.WriteString(paragraphText(p))
			}
			cells = append(cells, strings.TrimSpace(cell.String()))
		}
		b.WriteString("| ")
		b.WriteString(strings.Join(cells, " | "))
		b.WriteString(" |\n")
	}
	writeRow(tbl.Rows[0])
	first := tbl.Rows[0]
	b.WriteString("|" + strings.Repeat("---|", maxInt(len(first.Cells), 1)) + "\n")
	for _, row := range tbl.Rows[1:] {
		writeRow(row)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func writeDocx(markdown string) ([]byte, error) {
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		markdownToDocxXML(markdown) +
		`</w:body></w:document>`
	return buildDocxZip(docXML)
}

type mdBlock struct {
	Paragraph string
	Table     [][]string
}

var headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)

func parseMarkdownBlocks(markdown string) []mdBlock {
	lines := strings.Split(markdown, "\n")
	var blocks []mdBlock
	for i := 0; i < len(lines); {
		line := strings.TrimRight(lines[i], " \t\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			i++
			continue
		}
		if m := headingRe.FindStringSubmatch(trimmed); m != nil {
			blocks = append(blocks, mdBlock{Paragraph: trimmed})
			i++
			continue
		}
		if strings.HasPrefix(trimmed, "|") {
			var tableLines []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				tableLines = append(tableLines, strings.TrimSpace(lines[i]))
				i++
			}
			if rows := parseMarkdownTable(tableLines); len(rows) > 0 {
				blocks = append(blocks, mdBlock{Table: rows})
			}
			continue
		}
		blocks = append(blocks, mdBlock{Paragraph: trimmed})
		i++
	}
	return blocks
}

func parseMarkdownTable(lines []string) [][]string {
	var rows [][]string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "|")
		line = strings.TrimSuffix(line, "|")
		parts := strings.Split(line, "|")
		cells := make([]string, 0, len(parts))
		for _, p := range parts {
			cells = append(cells, strings.TrimSpace(p))
		}
		if isSeparatorRow(cells) {
			continue
		}
		rows = append(rows, cells)
	}
	return rows
}

func isSeparatorRow(cells []string) bool {
	for _, c := range cells {
		if !regexp.MustCompile(`^:?-+:?$`).MatchString(c) {
			return false
		}
	}
	return len(cells) > 0
}

func markdownToDocxXML(markdown string) string {
	var b strings.Builder
	for _, block := range parseMarkdownBlocks(markdown) {
		if block.Table != nil {
			b.WriteString(markdownTableXML(block.Table))
			continue
		}
		level := 0
		text := block.Paragraph
		if m := headingRe.FindStringSubmatch(block.Paragraph); m != nil {
			level = len(m[1])
			text = m[2]
		}
		if level > 0 {
			b.WriteString(`<w:p><w:pPr><w:pStyle w:val="Heading`)
			b.WriteString(fmt.Sprintf("%d", level))
			b.WriteString(`"/></w:pPr><w:r><w:t xml:space="preserve">`)
			b.WriteString(html.EscapeString(text))
			b.WriteString(`</w:t></w:r></w:p>`)
		} else {
			b.WriteString(`<w:p><w:r><w:t xml:space="preserve">`)
			b.WriteString(html.EscapeString(text))
			b.WriteString(`</w:t></w:r></w:p>`)
		}
	}
	return b.String()
}

func markdownTableXML(rows [][]string) string {
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="0" w:type="auto"/></w:tblPr><w:tblGrid>`)
	cols := 1
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	for i := 0; i < cols; i++ {
		b.WriteString(`<w:gridCol w:w="2400"/>`)
	}
	b.WriteString(`</w:tblGrid>`)
	for _, row := range rows {
		b.WriteString(`<w:tr>`)
		for _, cell := range row {
			b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="2400" w:type="dxa"/></w:tcPr><w:p><w:r><w:t xml:space="preserve">`)
			b.WriteString(html.EscapeString(cell))
			b.WriteString(`</w:t></w:r></w:p></w:tc>`)
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
	return b.String()
}

func buildDocxZip(documentXML string) ([]byte, error) {
	entries := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/document.xml": documentXML,
		"word/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading4"><w:name w:val="heading 4"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading5"><w:name w:val="heading 5"/></w:style>
<w:style w:type="paragraph" w:styleId="Heading6"><w:name w:val="heading 6"/></w:style>
</w:styles>`,
	}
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
