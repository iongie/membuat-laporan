package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"gitlab-report/internal/config"
	"gitlab-report/internal/docx"
	"gitlab-report/internal/gitlab"
	"gitlab-report/internal/ollama"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load(args)
	if err != nil {
		return err
	}

	ctx := context.Background()
	glClient := gitlab.NewClient(cfg.GitLabBaseURL, cfg.GitLabToken)
	aiClient := ollama.NewClient(cfg.OllamaURL, cfg.OllamaModel)

	currentUser, err := glClient.GetCurrentUser(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("User GitLab aktif: %s (@%s, %s)\n", currentUser.Name, currentUser.Username, currentUser.Email)

	repos := cfg.Repos
	if len(repos) == 0 {
		fmt.Println("repos.json tidak ditemukan/kosong, mengambil daftar proyek dari GitLab...")
		repos, err = glClient.ListUserProjects(ctx)
		if err != nil {
			return err
		}
	}
	if len(repos) == 0 {
		return fmt.Errorf("tidak ada proyek GitLab yang ditemukan")
	}

	loc := time.FixedZone("WIB", 7*3600)
	days, sourceMonth, sourceYear, err := fetchDailyCommitsWithFallback(ctx, glClient, repos, currentUser, cfg.Month, cfg.Year, cfg.MaxCommitsPerDay, loc, 12)
	if err != nil {
		return err
	}

	if sourceMonth != cfg.Month || sourceYear != cfg.Year {
		fmt.Printf("Tidak ada commit di %s %d; menggunakan commit terdekat sebelumnya dari %s %d.\n",
			gitlab.IndonesianMonth(cfg.Month), cfg.Year,
			gitlab.IndonesianMonth(sourceMonth), sourceYear)
	}

	schedule := gitlab.BuildFullMonthSchedule(cfg.Month, cfg.Year, days, loc)
	fmt.Printf("Menyiapkan %d hari kerja penuh untuk %s %d (maksimal %d commit/tanggal). Mengambil git diff & merangkum dengan %s...\n",
		len(schedule), gitlab.IndonesianMonth(cfg.Month), cfg.Year, cfg.MaxCommitsPerDay, cfg.OllamaModel)

	diffCache := make(map[string]string)
	reportCache := make(map[string]ollama.ActivityReport)
	entries := make([]docx.Entry, 0, len(schedule))

	for i, day := range schedule {
		for j := range day.Commits {
			c := &day.Commits[j]
			if c.ProjectID == "" {
				continue
			}
			if cached, ok := diffCache[c.ID]; ok {
				c.Diff = cached
				continue
			}
			diffText, err := glClient.FetchCommitDiff(ctx, c.ProjectID, c.ID)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Peringatan: gagal mengambil diff %s: %v\n", c.ShortID, err)
				continue
			}
			diffCache[c.ID] = diffText
			c.Diff = diffText
		}

		cacheKey := commitGroupKey(day.Commits)
		report, ok := reportCache[cacheKey]
		if !ok {
			fmt.Printf("[%d/%d] %s (%d commit, proyek: %s)...\n", i+1, len(schedule), day.DateLabel, len(day.Commits), day.ProjectName)
			var err error
			report, err = aiClient.SummarizeDay(ctx, day)
			if err != nil {
				return fmt.Errorf("gagal merangkum %s: %w", day.DateLabel, err)
			}
			reportCache[cacheKey] = report
		} else {
			fmt.Printf("[%d/%d] %s (menggunakan ringkasan fallback, proyek: %s)...\n", i+1, len(schedule), day.DateLabel, day.ProjectName)
		}

		entries = append(entries, docx.Entry{
			DateLabel: day.DateLabel,
			Title:     report.Judul,
			URL:       day.ProjectURL,
			Summary:   report.Ringkasan,
			Scope:     report.Cakupan,
			Impact:    report.Dampak,
			GitDiff:   formatDayDiffForDocx(day.Commits),
		})
	}

	if cfg.DryRun {
		fmt.Println("\n--- MODE DRY-RUN (tidak menulis .docx) ---")
		for _, e := range entries {
			fmt.Printf("\n%s\n%s\nUrl: %s\n%s\nDampak: %v\n", e.DateLabel, e.Title, e.URL, e.Summary, e.Impact)
		}
		return nil
	}

	monthName := gitlab.IndonesianMonth(cfg.Month)
	outputPath := cfg.OutputPath
	if outputPath == "" {
		outputPath = fmt.Sprintf("Laporan Aktivitas - %s %d.docx", monthName, cfg.Year)
	}

	if err := docx.Generate(cfg.TemplatePath, outputPath, monthName, cfg.Year, entries); err != nil {
		return err
	}

	fmt.Printf("Selesai! Laporan tersimpan di: %s\n", outputPath)
	return nil
}

type commitFetcher interface {
	FetchCommits(ctx context.Context, repo config.RepoConfig, since, until time.Time) ([]gitlab.Commit, error)
}

// fetchDailyCommitsWithFallback mengutamakan commit pada bulan/tahun target; jika kosong, mundur per bulan hingga maxLookbackMonths.
func fetchDailyCommitsWithFallback(
	ctx context.Context,
	fetcher commitFetcher,
	repos []config.RepoConfig,
	user gitlab.User,
	month, year, maxCommits int,
	loc *time.Location,
	maxLookbackMonths int,
) ([]gitlab.DailyCommits, int, int, error) {
	base := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)

	for offset := 0; offset <= maxLookbackMonths; offset++ {
		since := base.AddDate(0, -offset, 0)
		until := since.AddDate(0, 1, 0).Add(-time.Second)
		m, y := int(since.Month()), since.Year()

		fmt.Printf("Mengambil commit bulan %s %d dari %d proyek...\n", gitlab.IndonesianMonth(m), y, len(repos))
		var allCommits []gitlab.Commit
		for _, repo := range repos {
			commits, err := fetcher.FetchCommits(ctx, repo, since, until)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Peringatan: melewati proyek %s: %v\n", repo.ID, err)
				continue
			}
			allCommits = append(allCommits, commits...)
		}

		userCommits := gitlab.FilterCommitsByUser(allCommits, user, splitCSV(os.Getenv("GITLAB_AUTHOR_EMAILS")), splitCSV(os.Getenv("GITLAB_AUTHOR_NAMES")))
		days := gitlab.SelectDailyCommits(userCommits, maxCommits, loc)
		if len(days) > 0 {
			return days, m, y, nil
		}
	}

	return nil, 0, 0, fmt.Errorf("tidak ada commit milik user ditemukan pada %s %d hingga %d bulan sebelumnya",
		gitlab.IndonesianMonth(month), year, maxLookbackMonths)
}

func commitGroupKey(commits []gitlab.Commit) string {
	ids := make([]string, 0, len(commits))
	for _, c := range commits {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, ",")
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func formatDayDiffForDocx(commits []gitlab.Commit) string {
	var b strings.Builder
	for i, c := range commits {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(fmt.Sprintf("[%s] %s\n", c.ShortID, c.Title))
		if strings.TrimSpace(c.Diff) != "" {
			b.WriteString(strings.TrimSpace(c.Diff))
			b.WriteString("\n")
		}
	}
	return strings.TrimSpace(b.String())
}

