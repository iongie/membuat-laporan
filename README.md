# Generator Laporan Aktivitas GitLab ke DOCX

Alat CLI pribadi berbasis Go untuk mengambil maksimal 3 commit per tanggal dari GitLab, merangkumnya menggunakan Ollama (`qwen3-coder:30b`), dan menghasilkan file `.docx` sesuai struktur `Oktober 2026 - New Template.docx`.

## Persiapan
1. Salin `.env.example` ke `.env` (jika belum ada) dan isi `GITLAB_TOKEN`, `OLLAMA_URL`, serta `OLLAMA_MODEL`.
2. *(Opsional)* Salin `repos.example.json` ke `repos.json` untuk memetakan ID proyek GitLab ke nama aplikasi dan `Url:` yang tampil di laporan. Jika `repos.json` tidak dibuat, alat akan mengambil daftar proyek GitLab Anda secara otomatis.

## Cara Menjalankan
```powershell
# Jalankan langsung dengan Go
go run . --month 11 --year 2026

# Kostum rentang tanggal (misalnya tanggal 1 sampai 21 Desember 2026)
go run . --month 12 --year 2026 --start-day 1 --end-day 21

# Atau gunakan binary hasil build
.\gitlab-report.exe --month 11 --year 2026

# Mode dry-run (cek ringkasan AI tanpa menulis .docx)
.\gitlab-report.exe --month 11 --year 2026 --dry-run
```

## Opsi CLI
- `--month`: Bulan laporan (`1`-`12`, default: bulan berjalan)
- `--year`: Tahun laporan (default: tahun berjalan)
- `--start-day`: Tanggal awal laporan (`1`-`31`, default: `1`)
- `--end-day`: Tanggal akhir laporan (`1`-`31`, `0` = sampai akhir bulan, default: `0`)
- `--max-commits`: Maksimal commit per tanggal (default: `3`)
- `--template`: Path ke template `.docx` (default: `Oktober 2026 - New Template.docx`)
- `--repos`: Path ke file pemetaan repositori (default: `repos.json`)
- `--output`: Path file hasil `.docx` (default: `Laporan Aktivitas - <Bulan> <Tahun>.docx`)
- `--dry-run`: Menampilkan hasil ringkasan di terminal tanpa membuat file `.docx`

