package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gitlab-report/internal/gitlab"
)

// ActivityReport adalah hasil ringkasan terstruktur dari AI untuk satu tanggal.
type ActivityReport struct {
	Judul     string   `json:"judul"`
	Ringkasan string   `json:"ringkasan"`
	Cakupan   []string `json:"cakupan"`
	Dampak    []string `json:"dampak"`
}

// Client adalah klien HTTP untuk Ollama /api/chat.
type Client struct {
	baseURL    string
	model      string
	httpClient *http.Client
}

// NewClient membuat instance klien Ollama baru.
func NewClient(baseURL, model string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

type chatRequest struct {
	Model   string        `json:"model"`
	Stream  bool          `json:"stream"`
	Format  string        `json:"format"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Message chatMessage `json:"message"`
}

// SummarizeDay merangkum commit harian menjadi ActivityReport berbahasa Indonesia formal.
func (c *Client) SummarizeDay(ctx context.Context, day gitlab.DailyCommits) (ActivityReport, error) {
	prompt := buildPrompt(day)
	reqBody := chatRequest{
		Model:  c.model,
		Stream: false,
		Format: "json",
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: "Anda adalah asisten penyusun laporan aktivitas bulanan Tenaga Ahli System Development (Full stack Developer) instansi pemerintah dalam bahasa Indonesia formal. Jawab HANYA dengan JSON valid sesuai skema yang diminta.",
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return ActivityReport{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(payload))
	if err != nil {
		return ActivityReport{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ActivityReport{}, fmt.Errorf("gagal menghubungi Ollama (%s): %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ActivityReport{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ActivityReport{}, fmt.Errorf("Ollama mengembalikan status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var chatResp chatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return ActivityReport{}, fmt.Errorf("gagal mengurai respons Ollama: %w", err)
	}

	return ParseReportJSON(chatResp.Message.Content)
}

// ParseReportJSON mengurai dan memvalidasi JSON output dari LLM.
func ParseReportJSON(raw string) (ActivityReport, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var report ActivityReport
	if err := json.Unmarshal([]byte(cleaned), &report); err != nil {
		return ActivityReport{}, fmt.Errorf("output AI bukan JSON valid: %w (raw: %s)", err, cleaned)
	}

	report.Judul = strings.ToUpper(strings.TrimSpace(report.Judul))
	report.Ringkasan = strings.TrimSpace(report.Ringkasan)
	if report.Judul == "" || report.Ringkasan == "" {
		return ActivityReport{}, fmt.Errorf("output AI tidak lengkap: judul atau ringkasan kosong")
	}

	return report, nil
}

func buildPrompt(day gitlab.DailyCommits) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Tanggal: %s\n", day.DateLabel))
	if day.ProjectName != "" {
		b.WriteString(fmt.Sprintf("Nama Aplikasi/Proyek: %s\n", day.ProjectName))
	}
	b.WriteString("Daftar Commit:\n")
	for i, c := range day.Commits {
		b.WriteString(fmt.Sprintf("%d. [%s] %s", i+1, c.ShortID, c.Title))
		if c.Message != "" && c.Message != c.Title {
			b.WriteString(fmt.Sprintf(" — Detail: %s", strings.ReplaceAll(c.Message, "\n", " ")))
		}
		b.WriteString("\n")
		if strings.TrimSpace(c.Diff) != "" {
			b.WriteString("Git Diff:\n")
			b.WriteString(c.Diff)
			b.WriteString("\n")
		}
	}
	b.WriteString(`
Buat laporan aktivitas harian dalam format JSON dengan struktur persis berikut:
{
  "judul": "JUDUL AKTIVITAS SINGKAT DALAM HURUF KAPITAL DAN MENYEBUTKAN NAMA APLIKASI",
  "ringkasan": "Satu paragraf ringkasan pembaruan teknis yang jelas dan profesional dalam bahasa Indonesia.",
  "cakupan": [
    "Sub-judul Cakupan: Penjelasan singkat perubahan yang dilakukan.",
    "Sub-judul Cakupan 2: Penjelasan singkat perubahan lainnya."
  ],
  "dampak": [
    "Judul Dampak 1: Penjelasan manfaat bagi pengguna, sistem, atau tim.",
    "Judul Dampak 2: Penjelasan manfaat lainnya."
  ]
}
Pastikan minimal ada 2 poin dampak dan bahasa Indonesia yang rapi, formal, serta akurat sesuai commit di atas.`)
	return b.String()
}

