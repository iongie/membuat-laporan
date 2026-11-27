package docx

import (
	"archive/zip"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerate_FromRealTemplate(t *testing.T) {
	templatePath := filepath.Join("..", "..", "Oktober 2026 - New Template.docx")
	outputPath := filepath.Join(t.TempDir(), "Laporan-Test.docx")

	entries := []Entry{
		{
			DateLabel: "Kamis, 05 November 2026",
			Title:     "IMPLEMENTASI GENERATOR LAPORAN GO",
			URL:       "https://contoh.aplikasimu.my.id/",
			Summary:   "Pembaruan ini menambahkan generator laporan otomatis berbasis Go.",
			Scope:     []string{"Integrasi GitLab: Mengambil maksimal 3 commit per tanggal."},
			Impact:    []string{"Efisiensi Kerja: Mengurangi waktu pembuatan laporan bulanan."},
			GitDiff:   "[abc123] feat: tambah generator\n--- main.go\n+func main() {}",
		},
	}

	if err := Generate(templatePath, outputPath, "November", 2027, entries); err != nil {
		t.Fatalf("Generate gagal: %v", err)
	}

	zr, err := zip.OpenReader(outputPath)
	if err != nil {
		t.Fatalf("gagal membuka output zip: %v", err)
	}
	defer zr.Close()

	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			docXML = string(b)
			break
		}
	}

	checks := []string{
		">November</w:t>",
		"> 2027</w:t>",
		"http://schemas.microsoft.com/office/word/2026/wordml/cei",
		"Kamis, 05 November 2026",
		"IMPLEMENTASI GENERATOR LAPORAN GO",
		"Url: https://contoh.aplikasimu.my.id/",
		"[abc123] feat: tambah generator",
		"+func main() {}",
		"Pejabat Pelaksana Teknis Kegiatan",
		"BAGUS GEDE ARTA PERDANA",
	}
	for _, want := range checks {
		if !strings.Contains(docXML, want) {
			t.Errorf("word/document.xml tidak mengandung %q", want)
		}
	}
}

func TestRenderDiffColumn_FullDiff(t *testing.T) {
	var lines []string
	for i := 0; i < 80; i++ {
		lines = append(lines, "+baris perubahan kode lengkap tanpa pemotongan")
	}
	got := renderDiffColumn(strings.Join(lines, "\n"))
	if count := strings.Count(got, "<w:p>"); count != 80 {
		t.Fatalf("diharapkan semua 80 paragraf tampil penuh, dapat %d", count)
	}
}

