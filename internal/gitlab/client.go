package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"gitlab-report/internal/config"
)

// Commit merepresentasikan satu commit GitLab yang sudah diperkaya metadata proyek.
type Commit struct {
	ID            string
	ShortID       string
	Title         string
	Message       string
	Diff          string
	AuthorName    string
	AuthorEmail   string
	CommittedDate time.Time
	ProjectID     string
	ProjectName   string
	ProjectURL    string
}

// DailyCommits menyimpan maksimal N commit pada satu tanggal.
type DailyCommits struct {
	Date        time.Time
	DateLabel   string
	ProjectName string
	ProjectURL  string
	Commits     []Commit
}

// Client adalah klien REST API v4 GitLab.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// NewClient membuat instance klien GitLab baru.
func NewClient(baseURL, token string) *Client {
	cleanURL := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	cleanURL = strings.TrimSuffix(cleanURL, "/api/v4")
	return &Client{
		baseURL: cleanURL,
		token:   token,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type apiProject struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	PathWithNamespace string `json:"path_with_namespace"`
	WebURL            string `json:"web_url"`
	DefaultBranch     string `json:"default_branch"`
}

// User merepresentasikan akun GitLab yang sedang terautentikasi.
type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
}

// GetCurrentUser mengambil profil pengguna GitLab pemilik token saat ini.
func (c *Client) GetCurrentUser(ctx context.Context) (User, error) {
	endpoint := fmt.Sprintf("%s/api/v4/user", c.baseURL)
	var u User
	if err := c.getJSON(ctx, endpoint, &u); err != nil {
		return User{}, fmt.Errorf("gagal mengambil profil user GitLab: %w", err)
	}
	return u, nil
}

// FilterCommitsByUser menyaring commit agar hanya menyertakan commit milik user yang sedang aktif.
// Mendukung pencocokan email/nama persis, alias tambahan dari env, maupun awalan username/nama GitLab.
func FilterCommitsByUser(commits []Commit, user User, extraEmails, extraNames []string) []Commit {
	if user.Email == "" && user.Name == "" && user.Username == "" && len(extraEmails) == 0 && len(extraNames) == 0 {
		return commits
	}
	filtered := make([]Commit, 0, len(commits))
	for _, c := range commits {
		if commitMatchesUser(c, user, extraEmails, extraNames) {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

func commitMatchesUser(c Commit, user User, extraEmails, extraNames []string) bool {
	email := strings.ToLower(strings.TrimSpace(c.AuthorEmail))
	name := strings.ToLower(strings.TrimSpace(c.AuthorName))

	if user.Email != "" && email == strings.ToLower(strings.TrimSpace(user.Email)) {
		return true
	}
	for _, e := range extraEmails {
		if clean := strings.ToLower(strings.TrimSpace(e)); clean != "" && email == clean {
			return true
		}
	}
	if user.Name != "" && name == strings.ToLower(strings.TrimSpace(user.Name)) {
		return true
	}
	for _, n := range extraNames {
		if clean := strings.ToLower(strings.TrimSpace(n)); clean != "" && name == clean {
			return true
		}
	}

	uname := strings.ToLower(strings.TrimSpace(user.Username))
	if len(uname) >= 3 {
		if name == uname || strings.HasPrefix(name, uname+" ") || strings.HasPrefix(email, uname) {
			return true
		}
	}
	return false
}

type apiCommit struct {
	ID            string    `json:"id"`
	ShortID       string    `json:"short_id"`
	Title         string    `json:"title"`
	Message       string    `json:"message"`
	AuthorName    string    `json:"author_name"`
	AuthorEmail   string    `json:"author_email"`
	CommittedDate time.Time `json:"committed_date"`
}

// ListUserProjects mengambil daftar proyek yang diikuti pengguna sebagai fallback jika repos.json kosong.
func (c *Client) ListUserProjects(ctx context.Context) ([]config.RepoConfig, error) {
	endpoint := fmt.Sprintf("%s/api/v4/projects?membership=true&simple=true&per_page=50&order_by=last_activity_at", c.baseURL)
	var projects []apiProject
	if err := c.getJSON(ctx, endpoint, &projects); err != nil {
		return nil, fmt.Errorf("gagal mengambil daftar proyek GitLab: %w", err)
	}

	repos := make([]config.RepoConfig, 0, len(projects))
	for _, p := range projects {
		repos = append(repos, config.RepoConfig{
			ID:   p.PathWithNamespace,
			Name: strings.ToUpper(p.Name),
			URL:  p.WebURL,
		})
	}
	return repos, nil
}

// FetchCommits mengambil commit dari satu proyek GitLab dalam rentang waktu [since, until].
func (c *Client) FetchCommits(ctx context.Context, repo config.RepoConfig, since, until time.Time) ([]Commit, error) {
	projectID := url.PathEscape(repo.ID)
	var all []Commit

	for page := 1; page <= 10; page++ {
		q := url.Values{}
		q.Set("since", since.UTC().Format(time.RFC3339))
		q.Set("until", until.UTC().Format(time.RFC3339))
		q.Set("per_page", "100")
		q.Set("page", fmt.Sprintf("%d", page))
		if repo.Branch != "" {
			q.Set("ref_name", repo.Branch)
		} else {
			q.Set("all", "true")
		}

		endpoint := fmt.Sprintf("%s/api/v4/projects/%s/repository/commits?%s", c.baseURL, projectID, q.Encode())
		var batch []apiCommit
		if err := c.getJSON(ctx, endpoint, &batch); err != nil {
			return nil, fmt.Errorf("gagal mengambil commit proyek %s: %w", repo.ID, err)
		}
		if len(batch) == 0 {
			break
		}

		for _, item := range batch {
			all = append(all, Commit{
				ID:            item.ID,
				ShortID:       item.ShortID,
				Title:         strings.TrimSpace(item.Title),
				Message:       strings.TrimSpace(item.Message),
				AuthorName:    item.AuthorName,
				AuthorEmail:   item.AuthorEmail,
				CommittedDate: item.CommittedDate,
				ProjectID:     repo.ID,
				ProjectName:   repo.Name,
				ProjectURL:    repo.URL,
			})
		}

		if len(batch) < 100 {
			break
		}
	}

	return all, nil
}

// CommitDiff merepresentasikan satu file diff dari API GitLab.
type CommitDiff struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
	Diff    string `json:"diff"`
}

const maxDiffCharsPerCommit = 4000

// FetchCommitDiff mengambil diff kode dari satu commit GitLab dan memformatnya secara ringkas.
func (c *Client) FetchCommitDiff(ctx context.Context, projectID, sha string) (string, error) {
	endpoint := fmt.Sprintf("%s/api/v4/projects/%s/repository/commits/%s/diff", c.baseURL, url.PathEscape(projectID), url.PathEscape(sha))
	var diffs []CommitDiff
	if err := c.getJSON(ctx, endpoint, &diffs); err != nil {
		return "", err
	}
	return FormatCommitDiffs(diffs, maxDiffCharsPerCommit), nil
}

// FormatCommitDiffs memformat daftar diff menjadi teks ringkas dengan batas maksimal karakter, melewati file lock/generated.
func FormatCommitDiffs(diffs []CommitDiff, maxChars int) string {
	if maxChars <= 0 {
		maxChars = maxDiffCharsPerCommit
	}
	var b strings.Builder
	for _, d := range diffs {
		path := d.NewPath
		if path == "" {
			path = d.OldPath
		}
		if isIgnoredDiffFile(path) || strings.TrimSpace(d.Diff) == "" {
			continue
		}
		header := fmt.Sprintf("--- %s\n%s\n", path, strings.TrimSpace(d.Diff))
		if b.Len()+len(header) > maxChars {
			remaining := maxChars - b.Len()
			if remaining > 40 {
				b.WriteString(header[:remaining])
				b.WriteString("\n...(diff dipotong)")
			}
			break
		}
		b.WriteString(header)
	}
	return strings.TrimSpace(b.String())
}

func isIgnoredDiffFile(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, "package-lock.json") ||
		strings.HasSuffix(lower, "yarn.lock") ||
		strings.HasSuffix(lower, "pnpm-lock.yaml") ||
		strings.HasSuffix(lower, "go.sum") ||
		strings.HasSuffix(lower, ".min.js") ||
		strings.HasSuffix(lower, ".min.css")
}

func (c *Client) getJSON(ctx context.Context, endpoint string, target any) error {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("PRIVATE-TOKEN", c.token)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
		} else {
			body, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				lastErr = readErr
			} else if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return json.Unmarshal(body, target)
			} else {
				lastErr = fmt.Errorf("status HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
				if resp.StatusCode != http.StatusBadGateway && resp.StatusCode != http.StatusServiceUnavailable && resp.StatusCode != http.StatusGatewayTimeout && resp.StatusCode != http.StatusTooManyRequests {
					return lastErr
				}
			}
		}

		if attempt < 3 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
	}
	return lastErr
}

// SelectDailyCommits mengelompokkan commit per tanggal (zona waktu loc), memprioritaskan commit non-merge,
// dan membatasi maksimal maxPerDay commit per tanggal.
func SelectDailyCommits(commits []Commit, maxPerDay int, loc *time.Location) []DailyCommits {
	if maxPerDay <= 0 {
		maxPerDay = 3
	}
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}

	grouped := make(map[string][]Commit)
	for _, c := range commits {
		localTime := c.CommittedDate.In(loc)
		key := localTime.Format("2006-01-02")
		grouped[key] = append(grouped[key], c)
	}

	keys := make([]string, 0, len(grouped))
	for k := range grouped {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	result := make([]DailyCommits, 0, len(keys))
	for _, key := range keys {
		dayCommits := grouped[key]
		// Urutkan: commit non-merge lebih dulu, lalu terbaru lebih dulu.
		sort.SliceStable(dayCommits, func(i, j int) bool {
			mi := isMergeCommit(dayCommits[i].Title)
			mj := isMergeCommit(dayCommits[j].Title)
			if mi != mj {
				return !mi
			}
			return dayCommits[i].CommittedDate.After(dayCommits[j].CommittedDate)
		})

		if len(dayCommits) > maxPerDay {
			dayCommits = dayCommits[:maxPerDay]
		}

		// Pilih proyek dominan dari commit terpilih pada hari tersebut.
		projName, projURL := dominantProject(dayCommits)
		dayTime, _ := time.ParseInLocation("2006-01-02", key, loc)

		result = append(result, DailyCommits{
			Date:        dayTime,
			DateLabel:   FormatIndonesianDate(dayTime),
			ProjectName: projName,
			ProjectURL:  projURL,
			Commits:     dayCommits,
		})
	}

	return result
}

func isMergeCommit(title string) bool {
	lower := strings.ToLower(strings.TrimSpace(title))
	return strings.HasPrefix(lower, "merge branch") || strings.HasPrefix(lower, "merge remote-tracking") || strings.HasPrefix(lower, "merge pull request")
}

func dominantProject(commits []Commit) (string, string) {
	counts := make(map[string]int)
	urls := make(map[string]string)
	var bestName string
	bestCount := -1
	for _, c := range commits {
		counts[c.ProjectName]++
		if urls[c.ProjectName] == "" && c.ProjectURL != "" {
			urls[c.ProjectName] = c.ProjectURL
		}
		if counts[c.ProjectName] > bestCount {
			bestCount = counts[c.ProjectName]
			bestName = c.ProjectName
		}
	}
	return bestName, urls[bestName]
}

var indonesianDays = map[time.Weekday]string{
	time.Sunday:    "Minggu",
	time.Monday:    "Senin",
	time.Tuesday:   "Selasa",
	time.Wednesday: "Rabu",
	time.Thursday:  "Kamis",
	time.Friday:    "Jumat",
	time.Saturday:  "Sabtu",
}

var indonesianMonths = []string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

// FormatIndonesianDate memformat tanggal menjadi "Kamis, 01 Oktober 2026".
func FormatIndonesianDate(t time.Time) string {
	day := indonesianDays[t.Weekday()]
	month := IndonesianMonth(int(t.Month()))
	return fmt.Sprintf("%s, %02d %s %d", day, t.Day(), month, t.Year())
}

// IndonesianMonth mengembalikan nama bulan dalam bahasa Indonesia (1-12).
func IndonesianMonth(m int) string {
	if m < 1 || m > 12 {
		return ""
	}
	return indonesianMonths[m]
}

// BuildFullMonthSchedule menghasilkan jadwal 1 bulan penuh (hari kerja Senin-Jumat) untuk targetMonth/targetYear.
func BuildFullMonthSchedule(targetMonth, targetYear int, available []DailyCommits, allUserCommits []Commit, loc *time.Location) []DailyCommits {
	return BuildDateRangeSchedule(targetMonth, targetYear, 1, 0, available, allUserCommits, loc)
}

// BuildDateRangeSchedule menghasilkan jadwal hari kerja (Senin-Jumat) untuk rentang tanggal [startDay..endDay] di targetMonth/targetYear.
// Jika endDay == 0 atau melebihi jumlah hari di bulan tersebut, otomatis dibatasi sampai akhir bulan.
func BuildDateRangeSchedule(targetMonth, targetYear, startDay, endDay int, available []DailyCommits, allUserCommits []Commit, loc *time.Location) []DailyCommits {
	if len(available) == 0 && len(allUserCommits) == 0 {
		return nil
	}
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}

	firstOfMonth := time.Date(targetYear, time.Month(targetMonth), 1, 0, 0, 0, 0, loc)
	lastDayOfMonth := firstOfMonth.AddDate(0, 1, -1).Day()
	if startDay < 1 {
		startDay = 1
	}
	if endDay <= 0 || endDay > lastDayOfMonth {
		endDay = lastDayOfMonth
	}
	if startDay > endDay {
		return nil
	}

	startDate := time.Date(targetYear, time.Month(targetMonth), startDay, 0, 0, 0, 0, loc)
	endDate := time.Date(targetYear, time.Month(targetMonth), endDay, 0, 0, 0, 0, loc)

	byDate := make(map[string]DailyCommits, len(available))
	for _, d := range available {
		byDate[d.Date.In(loc).Format("2006-01-02")] = d
	}

	// Catat semua commit yang sudah dipakai pada tanggal eksak di rentang target.
	usedIDs := make(map[string]bool)
	for cur := startDate; !cur.After(endDate); cur = cur.AddDate(0, 0, 1) {
		if cur.Weekday() == time.Saturday || cur.Weekday() == time.Sunday {
			continue
		}
		if exact, ok := byDate[cur.Format("2006-01-02")]; ok {
			for _, c := range exact.Commits {
				usedIDs[c.ID] = true
			}
		}
	}

	// Bangun pool dari commit yang belum terpakai sama sekali (prioritaskan non-merge).
	var unusedPool []Commit
	var allPool []Commit
	seen := make(map[string]bool)
	for _, c := range allUserCommits {
		if seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		allPool = append(allPool, c)
		if !usedIDs[c.ID] {
			unusedPool = append(unusedPool, c)
		}
	}
	if len(allPool) == 0 {
		for _, d := range available {
			for _, c := range d.Commits {
				if seen[c.ID] {
					continue
				}
				seen[c.ID] = true
				allPool = append(allPool, c)
				if !usedIDs[c.ID] {
					unusedPool = append(unusedPool, c)
				}
			}
		}
	}

	sort.SliceStable(unusedPool, func(i, j int) bool {
		mi := isMergeCommit(unusedPool[i].Title)
		mj := isMergeCommit(unusedPool[j].Title)
		if mi != mj {
			return !mi
		}
		return unusedPool[i].CommittedDate.Before(unusedPool[j].CommittedDate)
	})

	var schedule []DailyCommits
	unusedIdx := 0
	allIdx := 0

	for cur := startDate; !cur.After(endDate); cur = cur.AddDate(0, 0, 1) {
		wd := cur.Weekday()
		if wd == time.Saturday || wd == time.Sunday {
			continue
		}

		key := cur.Format("2006-01-02")
		if exact, ok := byDate[key]; ok {
			schedule = append(schedule, exact)
			continue
		}

		var chosenCommit Commit
		if unusedIdx < len(unusedPool) {
			chosenCommit = unusedPool[unusedIdx]
			unusedIdx++
		} else if len(allPool) > 0 {
			chosenCommit = allPool[allIdx%len(allPool)]
			allIdx++
		} else {
			continue
		}

		schedule = append(schedule, DailyCommits{
			Date:        cur,
			DateLabel:   FormatIndonesianDate(cur),
			ProjectName: chosenCommit.ProjectName,
			ProjectURL:  chosenCommit.ProjectURL,
			Commits:     []Commit{chosenCommit},
		})
	}

	return schedule
}

