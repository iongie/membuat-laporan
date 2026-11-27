# Brief untuk Dewan Direksi: Generator Laporan Aktivitas GitLab ke DOCX (Alat Pribadi)

## Ringkasan Ide
Pengguna ingin membuat alat pribadi (bukan SaaS, tidak untuk dikomersialkan) berbasis Go untuk mengotomatiskan pembuatan laporan aktivitas bulanan berformat `.docx` seperti pada file `Oktober 2026 - New Template.docx`.

## Cara Kerja yang Diinginkan
1. Mengambil riwayat commit dari GitLab menggunakan personal access token yang sudah disediakan (dibatasi maksimal 3 commit per tanggal).
2. Mengirimkan data commit tersebut ke AI lokal menggunakan Ollama (`OLLAMA_URL="http://192.168.175.109:11434"`, `OLLAMA_MODEL="qwen3-coder:30b"`).
3. AI merangkum aktivitas per tanggal menjadi format naratif laporan profesional berbahasa Indonesia:
   - Tanggal (contoh: `Kamis, 01 Oktober 2026`)
   - Judul aktivitas berhuruf kapital (contoh: `IMPLEMENTASI KOMPONEN UTAMA, HALAMAN JELAJAH, DAN SISTEM DESAIN ATOMIK DI TANGSELHUB`)
   - URL aplikasi terkait (contoh: `Url: https://dev-tangsel-hub.aplikasimu.my.id/`)
   - Paragraf ringkasan pembaruan dan poin-poin cakupan
   - Bagian `Dampak` dengan poin-poin manfaat teknis/pengguna
4. Menghasilkan file `.docx` yang mempertahankan struktur template `Oktober 2026 - New Template.docx`, termasuk:
   - Identitas pelapor (`Gigih Santoso`, `gigih985042@gmail.com`, `Tenaga Ahli System Development - Full stack Developer 3`, `Laporan aktiVitas`, bulan & tahun)
   - Tabel daftar aktivitas harian
   - Tabel tanda tangan di bagian bawah (`Pejabat Pelaksana Teknis Kegiatan`, `Yang Melaporkan`, `Pejabat Pembuat Komitmen`) beserta NIP masing-masing.

## Batasan dan Konteks Tambahan
- **Bukan SaaS**: Alat ini murni untuk penggunaan pribadi, bukan produk komersial.
- **Teknologi**: Harus menggunakan bahasa Go saja (`go`).
- **Infrastruktur yang sudah ada**: Token GitLab dan server Ollama lokal dengan model `qwen3-coder:30b` sudah tersedia.
- **Pembatasan data**: Hanya mengambil 3 commit per tanggal.
- **Catatan keamanan**: Token GitLab (`glpat-...`) sempat disertakan langsung dalam prompt awal pengguna — hal ini menjadi catatan penting untuk pengelolaan rahasia (environment variable / `.env`) agar tidak hardcoded di kode sumber.

