package gitlab

import (
	"testing"
	"time"
)

func TestSelectDailyCommits_MaxThreeAndNonMergePriority(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	day1 := time.Date(2026, 11, 5, 10, 0, 0, 0, loc)

	commits := []Commit{
		{ID: "1", ShortID: "1", Title: "Merge branch 'dev' into 'main'", CommittedDate: day1.Add(4 * time.Hour), ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "2", ShortID: "2", Title: "feat: tambah halaman login", CommittedDate: day1.Add(1 * time.Hour), ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "3", ShortID: "3", Title: "fix: perbaiki validasi form", CommittedDate: day1.Add(2 * time.Hour), ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "4", ShortID: "4", Title: "refactor: rapikan service auth", CommittedDate: day1.Add(3 * time.Hour), ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "5", ShortID: "5", Title: "chore: update readme", CommittedDate: day1, ProjectName: "APP", ProjectURL: "https://app.test"},
	}

	got := SelectDailyCommits(commits, 3, loc)
	if len(got) != 1 {
		t.Fatalf("diharapkan 1 tanggal, dapat %d", len(got))
	}
	if len(got[0].Commits) != 3 {
		t.Fatalf("diharapkan 3 commit, dapat %d", len(got[0].Commits))
	}
	for _, c := range got[0].Commits {
		if c.ID == "1" {
			t.Fatalf("commit merge seharusnya tidak diprioritaskan saat ada >= 3 commit non-merge")
		}
	}
	if got[0].DateLabel != "Kamis, 05 November 2026" {
		t.Fatalf("format tanggal salah: %s", got[0].DateLabel)
	}
}

func TestFormatCommitDiffs_TruncatesAndSkipsLockfiles(t *testing.T) {
	diffs := []CommitDiff{
		{OldPath: "package-lock.json", NewPath: "package-lock.json", Diff: "@@ -1,100 +1,100 @@\n+huge lockfile"},
		{OldPath: "main.go", NewPath: "main.go", Diff: "@@ -1,2 +1,3 @@\n+fmt.Println(\"ok\")"},
	}
	got := FormatCommitDiffs(diffs, 200)
	if got == "" {
		t.Fatal("diharapkan diff tidak kosong")
	}
	if len(got) > 220 {
		t.Fatalf("diff melebihi batas panjang: %d", len(got))
	}
	if contains(got, "package-lock.json") {
		t.Fatal("package-lock.json seharusnya dilewati")
	}
	if !contains(got, "main.go") {
		t.Fatal("main.go seharusnya disertakan")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestBuildFullMonthSchedule_FullWorkingDays(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	d := time.Date(2026, 11, 2, 0, 0, 0, 0, loc)
	allUser := []Commit{
		{ID: "c1", ShortID: "c1", Title: "feat: awal bulan", ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "c2", ShortID: "c2", Title: "feat: fitur kedua", ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "c3", ShortID: "c3", Title: "feat: cadangan 1", ProjectName: "APP", ProjectURL: "https://app.test"},
		{ID: "c4", ShortID: "c4", Title: "feat: cadangan 2", ProjectName: "APP", ProjectURL: "https://app.test"},
	}
	available := []DailyCommits{
		{
			Date:        d,
			DateLabel:   FormatIndonesianDate(d),
			ProjectName: "APP",
			ProjectURL:  "https://app.test",
			Commits:     []Commit{allUser[0], allUser[1]},
		},
	}

	got := BuildFullMonthSchedule(11, 2026, available, allUser, loc)
	// November 2026 memiliki 21 hari kerja (Senin-Jumat).
	if len(got) != 21 {
		t.Fatalf("diharapkan 21 hari kerja untuk November 2026, dapat %d", len(got))
	}
	if got[0].DateLabel != "Senin, 02 November 2026" {
		t.Fatalf("hari kerja pertama salah: %s", got[0].DateLabel)
	}
	if got[1].Commits[0].ID != "c3" || got[2].Commits[0].ID != "c4" {
		t.Fatalf("diharapkan fallback memakai commit yang belum terpakai (c3, c4), dapat %s dan %s", got[1].Commits[0].ID, got[2].Commits[0].ID)
	}
	if got[len(got)-1].DateLabel != "Senin, 30 November 2026" {
		t.Fatalf("hari kerja terakhir salah: %s", got[len(got)-1].DateLabel)
	}
}

func TestFilterCommitsByUser(t *testing.T) {
	user := User{Username: "gigih", Name: "gigih", Email: "gigih@gmail.com"}
	commits := []Commit{
		{ID: "1", AuthorName: "gigih santoso", AuthorEmail: "gigih985042@gmail.com"},
		{ID: "2", AuthorName: "druzxh", AuthorEmail: "badrudin.on@gmail.com"},
		{ID: "3", AuthorName: "gigih", AuthorEmail: "other@example.com"},
		{ID: "4", AuthorName: "Someone Else", AuthorEmail: "alias@example.com"},
	}

	got := FilterCommitsByUser(commits, user, []string{"alias@example.com"}, nil)
	if len(got) != 3 {
		t.Fatalf("diharapkan 3 commit milik user, dapat %d", len(got))
	}
	if got[0].ID != "1" || got[1].ID != "3" || got[2].ID != "4" {
		t.Fatalf("commit yang lolos filter tidak sesuai: %+v", got)
	}
}

func TestBuildDateRangeSchedule_CustomRange(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	allUser := []Commit{
		{ID: "c1", ShortID: "c1", Title: "feat: satu", ProjectName: "APP", ProjectURL: "https://app.test"},
	}
	// Desember 2026 tanggal 1-21 memiliki 15 hari kerja (Senin-Jumat).
	got := BuildDateRangeSchedule(12, 2026, 1, 21, nil, allUser, loc)
	if len(got) != 15 {
		t.Fatalf("diharapkan 15 hari kerja untuk 1-21 Desember 2026, dapat %d", len(got))
	}
	if got[0].DateLabel != "Selasa, 01 Desember 2026" {
		t.Fatalf("hari pertama salah: %s", got[0].DateLabel)
	}
	if got[len(got)-1].DateLabel != "Senin, 21 Desember 2026" {
		t.Fatalf("hari terakhir salah: %s", got[len(got)-1].DateLabel)
	}
}

