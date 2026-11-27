package ollama

import (
	"strings"
	"testing"

	"gitlab-report/internal/gitlab"
)

func TestParseReportJSON(t *testing.T) {
	raw := "```json\n" + `{
		"judul": "implementasi fitur ekspor laporan",
		"ringkasan": "Pembaruan ini menambahkan fitur ekspor laporan bulanan.",
		"cakupan": ["Modul Ekspor: Menambahkan generator DOCX."],
		"dampak": ["Efisiensi Waktu: Mempercepat penyusunan laporan."]
	}` + "\n```"

	rep, err := ParseReportJSON(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rep.Judul != "IMPLEMENTASI FITUR EKSPOR LAPORAN" {
		t.Fatalf("judul tidak uppercase: %s", rep.Judul)
	}
	if len(rep.Dampak) != 1 {
		t.Fatalf("diharapkan 1 dampak, dapat %d", len(rep.Dampak))
	}
}

func TestParseReportJSON_EmptyFields(t *testing.T) {
	_, err := ParseReportJSON(`{"judul":"","ringkasan":""}`)
	if err == nil {
		t.Fatal("diharapkan error saat judul/ringkasan kosong")
	}
}

func TestBuildPrompt_IncludesDiff(t *testing.T) {
	day := gitlab.DailyCommits{
		DateLabel:   "Kamis, 05 November 2026",
		ProjectName: "TANGSELHUB",
		Commits: []gitlab.Commit{
			{ShortID: "abc123", Title: "feat: tambah login", Diff: "--- main.go\n+func login() {}"},
		},
	}
	prompt := buildPrompt(day)
	if !strings.Contains(prompt, "Git Diff:") || !strings.Contains(prompt, "+func login() {}") {
		t.Fatalf("prompt tidak menyertakan git diff:\n%s", prompt)
	}
}

