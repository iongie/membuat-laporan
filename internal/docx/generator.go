package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Entry merepresentasikan satu baris aktivitas harian pada laporan DOCX.
type Entry struct {
	DateLabel string
	Title     string
	URL       string
	Summary   string
	Scope     []string
	Impact    []string
	GitDiff   string
}

type paraStyle struct {
	pPr string
	rPr string
}

// Generate membuat file .docx baru berdasarkan templatePath dengan mengganti bulan, tahun, dan baris aktivitas.
func Generate(templatePath, outputPath, monthName string, year int, entries []Entry) error {
	zr, err := zip.OpenReader(templatePath)
	if err != nil {
		return fmt.Errorf("gagal membuka template %s: %w", templatePath, err)
	}
	defer zr.Close()

	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			b, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				return err
			}
			docXML = string(b)
			break
		}
	}
	if docXML == "" {
		return errors.New("word/document.xml tidak ditemukan di template")
	}

	updatedXML, err := updateDocumentXML(docXML, monthName, year, entries)
	if err != nil {
		return err
	}

	outFile, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("gagal membuat file output %s: %w", outputPath, err)
	}
	defer outFile.Close()

	zw := zip.NewWriter(outFile)
	for _, f := range zr.File {
		w, err := zw.Create(f.Name)
		if err != nil {
			_ = zw.Close()
			return err
		}
		if f.Name == "word/document.xml" {
			if _, err := io.WriteString(w, updatedXML); err != nil {
				_ = zw.Close()
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			_ = zw.Close()
			return err
		}
		if _, err := io.Copy(w, rc); err != nil {
			_ = rc.Close()
			_ = zw.Close()
			return err
		}
		_ = rc.Close()
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("gagal menutup arsip docx: %w", err)
	}
	return nil
}

func updateDocumentXML(docXML, monthName string, year int, entries []Entry) (string, error) {
	// 1. Temukan tabel aktivitas utama (<w:tbl> pertama di dalam body) dan perbarui cover sebelum tabel.
	tblStart, tblEnd, ok := findFirstTagBlock(docXML, "w:tbl")
	if !ok {
		return "", errors.New("tabel aktivitas (<w:tbl>) tidak ditemukan di word/document.xml")
	}

	coverBlock := docXML[:tblStart]
	coverBlock = strings.ReplaceAll(coverBlock, ">Oktober</w:t>", ">"+escapeXML(monthName)+"</w:t>")
	coverBlock = strings.ReplaceAll(coverBlock, "> 2026</w:t>", "> "+strconv.Itoa(year)+"</w:t>")
	coverBlock = strings.ReplaceAll(coverBlock, ">2026</w:t>", ">"+strconv.Itoa(year)+"</w:t>")

	tblBlock := docXML[tblStart:tblEnd]

	firstRowStart, firstRowEnd, ok := findFirstTagBlock(tblBlock, "w:tr")
	if !ok {
		return "", errors.New("baris template (<w:tr>) tidak ditemukan di tabel aktivitas")
	}
	lastRowEnd := strings.LastIndex(tblBlock, "</w:tr>")
	if lastRowEnd < firstRowEnd {
		return "", errors.New("struktur penutup </w:tr> tidak valid")
	}
	lastRowEnd += len("</w:tr>")

	templateRow := tblBlock[firstRowStart:firstRowEnd]
	newRowsXML, err := buildRowsFromTemplate(templateRow, entries)
	if err != nil {
		return "", err
	}

	updatedTbl := tblBlock[:firstRowStart] + newRowsXML + tblBlock[lastRowEnd:]
	return coverBlock + updatedTbl + docXML[tblEnd:], nil
}

func buildRowsFromTemplate(templateRow string, entries []Entry) (string, error) {
	trPr := ""
	if s, e, ok := findFirstTagBlock(templateRow, "w:trPr"); ok {
		trPr = templateRow[s:e]
	}

	cells := findAllTagBlocks(templateRow, "w:tc")
	if len(cells) < 2 {
		return "", fmt.Errorf("baris template harus memiliki minimal 2 kolom, ditemukan %d", len(cells))
	}

	cell0 := cells[0]
	cell1 := cells[1]

	tcPr0 := extractTagOrEmpty(cell0, "w:tcPr")
	tcPr1 := extractTagOrEmpty(cell1, "w:tcPr")

	paras := findAllTagBlocks(cell0, "w:p")
	if len(paras) < 11 {
		return "", fmt.Errorf("struktur paragraf baris template tidak sesuai (ditemukan %d paragraf)", len(paras))
	}

	spacerStyle := extractParaStyle(paras[0])
	dateStyle := extractParaStyle(paras[1])
	titleStyle := extractParaStyle(paras[3])
	urlStyle := extractParaStyle(paras[5])
	bodyStyle := extractParaStyle(paras[7])
	dampakTitleStyle := extractParaStyle(paras[9])
	bulletStyle := extractParaStyle(paras[10])

	var out strings.Builder
	for _, entry := range entries {
		out.WriteString("<w:tr>")
		out.WriteString(trPr)

		// Kolom 0: Konten laporan aktivitas.
		out.WriteString("<w:tc>")
		out.WriteString(tcPr0)
		out.WriteString(renderPara(spacerStyle, ""))
		out.WriteString(renderPara(dateStyle, entry.DateLabel))
		out.WriteString(renderPara(spacerStyle, ""))
		out.WriteString(renderPara(titleStyle, strings.ToUpper(entry.Title)))
		out.WriteString(renderPara(spacerStyle, ""))
		if strings.TrimSpace(entry.URL) != "" {
			out.WriteString(renderPara(urlStyle, "Url: "+strings.TrimSpace(entry.URL)))
			out.WriteString(renderPara(spacerStyle, ""))
		}
		out.WriteString(renderPara(bodyStyle, entry.Summary))
		for _, item := range entry.Scope {
			if strings.TrimSpace(item) != "" {
				out.WriteString(renderPara(bulletStyle, item))
			}
		}
		out.WriteString(renderPara(spacerStyle, ""))
		out.WriteString(renderPara(dampakTitleStyle, "Dampak"))
		for _, imp := range entry.Impact {
			if strings.TrimSpace(imp) != "" {
				out.WriteString(renderPara(bulletStyle, imp))
			}
		}
		out.WriteString(renderPara(spacerStyle, ""))
		out.WriteString("</w:tc>")

		// Kolom 1: Menampilkan git diff di samping deskripsi aktivitas.
		out.WriteString("<w:tc>")
		out.WriteString(tcPr1)
		out.WriteString(renderDiffColumn(entry.GitDiff))
		out.WriteString("</w:tc>")

		out.WriteString("</w:tr>")
	}

	return out.String(), nil
}

func renderPara(style paraStyle, text string) string {
	var b strings.Builder
	b.WriteString("<w:p>")
	b.WriteString(style.pPr)
	if text != "" {
		b.WriteString("<w:r>")
		b.WriteString(style.rPr)
		b.WriteString(`<w:t xml:space="preserve">`)
		b.WriteString(escapeXML(text))
		b.WriteString("</w:t></w:r>")
	}
	b.WriteString("</w:p>")
	return b.String()
}

func renderDiffColumn(diffText string) string {
	trimmed := strings.TrimSpace(diffText)
	if trimmed == "" {
		return "<w:p/>"
	}
	rawLines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")

	var b strings.Builder
	for _, line := range rawLines {
		color := "222222"
		bold := ""
		switch {
		case strings.HasPrefix(line, "[") || strings.HasPrefix(line, "--- "):
			color = "003366"
			bold = "<w:b/>"
		case strings.HasPrefix(line, "@@"):
			color = "0055AA"
		case strings.HasPrefix(line, "+"):
			color = "006600"
		case strings.HasPrefix(line, "-"):
			color = "990000"
		}
		b.WriteString(`<w:p><w:pPr><w:spacing w:before="0" w:after="20" w:line="220" w:lineRule="auto"/></w:pPr>`)
		if line != "" {
			b.WriteString(`<w:r><w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/>`)
			b.WriteString(bold)
			b.WriteString(`<w:color w:val="`)
			b.WriteString(color)
			b.WriteString(`"/><w:sz w:val="15"/><w:szCs w:val="15"/></w:rPr><w:t xml:space="preserve">`)
			b.WriteString(escapeXML(line))
			b.WriteString("</w:t></w:r>")
		}
		b.WriteString("</w:p>")
	}
	return b.String()
}

func extractParaStyle(pXML string) paraStyle {
	return paraStyle{
		pPr: extractTagOrEmpty(pXML, "w:pPr"),
		rPr: extractRunRPr(pXML),
	}
}

func extractRunRPr(pXML string) string {
	rStart, rEnd, ok := findFirstTagBlock(pXML, "w:r")
	if !ok {
		return ""
	}
	return extractTagOrEmpty(pXML[rStart:rEnd], "w:rPr")
}

func extractTagOrEmpty(s, tag string) string {
	start, end, ok := findFirstTagBlock(s, tag)
	if !ok {
		return ""
	}
	return s[start:end]
}

func findAllTagBlocks(s, tag string) []string {
	var blocks []string
	offset := 0
	for offset < len(s) {
		start, end, ok := findFirstTagBlock(s[offset:], tag)
		if !ok {
			break
		}
		blocks = append(blocks, s[offset+start:offset+end])
		offset += end
	}
	return blocks
}

// findFirstTagBlock mencari blok XML terluar <tag ...>...</tag> atau <tag .../> dengan menghitung kedalaman tag bersarang.
func findFirstTagBlock(s, tag string) (int, int, bool) {
	openPrefix := "<" + tag
	closeTag := "</" + tag + ">"

	idx := 0
	start := -1
	for idx < len(s) {
		pos := strings.Index(s[idx:], openPrefix)
		if pos == -1 {
			return 0, 0, false
		}
		cand := idx + pos
		after := cand + len(openPrefix)
		if after < len(s) && (s[after] == ' ' || s[after] == '>' || s[after] == '/') {
			start = cand
			break
		}
		idx = after
	}
	if start == -1 {
		return 0, 0, false
	}

	// Cek self-closing pada tag pembuka.
	gt := strings.IndexByte(s[start:], '>')
	if gt == -1 {
		return 0, 0, false
	}
	if s[start+gt-1] == '/' {
		return start, start + gt + 1, true
	}

	depth := 1
	cursor := start + gt + 1
	for cursor < len(s) && depth > 0 {
		nextOpen := findNextOpenTag(s, cursor, openPrefix)
		nextClose := strings.Index(s[cursor:], closeTag)
		if nextClose == -1 {
			return 0, 0, false
		}
		nextCloseAbs := cursor + nextClose

		if nextOpen != -1 && nextOpen < nextCloseAbs {
			innerGT := strings.IndexByte(s[nextOpen:], '>')
			if innerGT == -1 {
				return 0, 0, false
			}
			if s[nextOpen+innerGT-1] != '/' {
				depth++
			}
			cursor = nextOpen + innerGT + 1
		} else {
			depth--
			cursor = nextCloseAbs + len(closeTag)
		}
	}

	if depth != 0 {
		return 0, 0, false
	}
	return start, cursor, true
}

func findNextOpenTag(s string, from int, openPrefix string) int {
	idx := from
	for idx < len(s) {
		pos := strings.Index(s[idx:], openPrefix)
		if pos == -1 {
			return -1
		}
		cand := idx + pos
		after := cand + len(openPrefix)
		if after < len(s) && (s[after] == ' ' || s[after] == '>' || s[after] == '/') {
			return cand
		}
		idx = after
	}
	return -1
}

func escapeXML(text string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(text))
	return buf.String()
}

