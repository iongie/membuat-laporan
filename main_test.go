package main

import (
	"context"
	"testing"
	"time"

	"gitlab-report/internal/config"
	"gitlab-report/internal/gitlab"
)

type stubFetcher struct {
	byMonth map[string][]gitlab.Commit
}

func (s stubFetcher) FetchCommits(_ context.Context, _ config.RepoConfig, since, _ time.Time) ([]gitlab.Commit, error) {
	return s.byMonth[since.Format("2006-01")], nil
}

func TestFetchDailyCommitsWithFallback(t *testing.T) {
	loc := time.FixedZone("WIB", 7*3600)
	octTime := time.Date(2026, 10, 12, 9, 0, 0, 0, loc)

	fetcher := stubFetcher{
		byMonth: map[string][]gitlab.Commit{
			"2026-10": {
				{ID: "a1", ShortID: "a1", Title: "feat: oktober", CommittedDate: octTime, ProjectName: "APP"},
			},
		},
	}

	repos := []config.RepoConfig{{ID: "g/p", Name: "APP"}}
	user := gitlab.User{Name: "Gigih", Email: "gigih@example.com"}
	fetcher.byMonth["2026-10"][0].AuthorEmail = "gigih@example.com"
	days, allUser, gotMonth, gotYear, err := fetchDailyCommitsWithFallback(context.Background(), fetcher, repos, user, 11, 2026, 3, loc, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotMonth != 10 || gotYear != 2026 {
		t.Fatalf("diharapkan fallback ke 10/2026, dapat %d/%d", gotMonth, gotYear)
	}
	if len(days) != 1 || days[0].Commits[0].ID != "a1" || len(allUser) != 1 {
		t.Fatalf("hasil commit tidak sesuai: %+v", days)
	}
}

