package config

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// RepoConfig memetakan proyek GitLab ke nama tampilan dan URL aplikasi.
type RepoConfig struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Branch string `json:"branch,omitempty"`
}

// Config menyimpan seluruh konfigurasi aplikasi CLI.
type Config struct {
	GitLabBaseURL    string
	GitLabToken      string
	OllamaURL        string
	OllamaModel      string
	TemplatePath     string
	ReposConfigPath  string
	OutputPath       string
	Month            int
	Year             int
	StartDay         int
	EndDay           int
	MaxCommitsPerDay int
	DryRun           bool
	Repos            []RepoConfig
}

// Load memuat konfigurasi dari file .env, flag CLI, dan repos.json.
func Load(args []string) (Config, error) {
	now := time.Now()
	fs := flag.NewFlagSet("gitlab-report", flag.ContinueOnError)

	envPath := fs.String("env", ".env", "Path ke file .env")
	month := fs.Int("month", int(now.Month()), "Bulan laporan (1-12)")
	year := fs.Int("year", now.Year(), "Tahun laporan (mis. 2026)")
	startDay := fs.Int("start-day", 1, "Tanggal awal laporan (1-31)")
	endDay := fs.Int("end-day", 0, "Tanggal akhir laporan (1-31, 0 = akhir bulan)")
	templatePath := fs.String("template", "", "Path template .docx")
	reposPath := fs.String("repos", "", "Path file konfigurasi repos.json")
	outputPath := fs.String("output", "", "Path file output .docx")
	maxCommits := fs.Int("max-commits", 0, "Maksimal commit per tanggal")
	dryRun := fs.Bool("dry-run", false, "Tampilkan ringkasan tanpa menulis file .docx")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if err := loadEnvFile(*envPath); err != nil {
		return Config{}, fmt.Errorf("gagal membaca %s: %w", *envPath, err)
	}

	if *month < 1 || *month > 12 {
		return Config{}, fmt.Errorf("bulan tidak valid: %d (harus 1-12)", *month)
	}
	if *year < 2000 || *year > 2100 {
		return Config{}, fmt.Errorf("tahun tidak valid: %d", *year)
	}
	if *startDay < 1 || *startDay > 31 {
		return Config{}, fmt.Errorf("start-day tidak valid: %d (harus 1-31)", *startDay)
	}
	if *endDay < 0 || *endDay > 31 {
		return Config{}, fmt.Errorf("end-day tidak valid: %d (harus 0-31)", *endDay)
	}
	if *endDay > 0 && *endDay < *startDay {
		return Config{}, fmt.Errorf("end-day (%d) tidak boleh lebih kecil dari start-day (%d)", *endDay, *startDay)
	}

	cfg := Config{
		GitLabBaseURL:    strings.TrimRight(envOrDefault("GITLAB_BASE_URL", "https://gitlab.com"), "/"),
		GitLabToken:      strings.TrimSpace(os.Getenv("GITLAB_TOKEN")),
		OllamaURL:        strings.TrimRight(envOrDefault("OLLAMA_URL", "http://192.168.175.109:11434"), "/"),
		OllamaModel:      envOrDefault("OLLAMA_MODEL", "qwen3-coder:30b"),
		TemplatePath:     firstNonEmpty(*templatePath, envOrDefault("TEMPLATE_PATH", "Oktober 2026 - New Template.docx")),
		ReposConfigPath:  firstNonEmpty(*reposPath, envOrDefault("REPOS_CONFIG", "repos.json")),
		OutputPath:       strings.TrimSpace(*outputPath),
		Month:            *month,
		Year:             *year,
		StartDay:         *startDay,
		EndDay:           *endDay,
		MaxCommitsPerDay: 3,
		DryRun:           *dryRun,
	}

	if v := strings.TrimSpace(os.Getenv("MAX_COMMITS_PER_DAY")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			cfg.MaxCommitsPerDay = parsed
		}
	}
	if *maxCommits > 0 {
		cfg.MaxCommitsPerDay = *maxCommits
	}

	if cfg.GitLabToken == "" {
		return Config{}, errors.New("GITLAB_TOKEN wajib diisi di .env atau environment variable")
	}
	if cfg.OllamaURL == "" {
		return Config{}, errors.New("OLLAMA_URL wajib diisi di .env atau environment variable")
	}
	if cfg.OllamaModel == "" {
		return Config{}, errors.New("OLLAMA_MODEL wajib diisi di .env atau environment variable")
	}

	repos, err := loadReposConfig(cfg.ReposConfigPath)
	if err != nil {
		return Config{}, err
	}
	cfg.Repos = repos

	return cfg, nil
}

func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

func loadReposConfig(path string) ([]RepoConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal membaca %s: %w", path, err)
	}
	var repos []RepoConfig
	if err := json.Unmarshal(data, &repos); err != nil {
		return nil, fmt.Errorf("format JSON %s tidak valid: %w", path, err)
	}
	return repos, nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

