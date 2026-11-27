# Lensa Product
Score: 7 | Vote: FUND IF

## Yang Kuat
- **Fokus yang sangat tajam:** Dalam Lensa Product, kekuatan terbesarnya adalah keberanian untuk berkata tidak pada hal yang tidak perlu. Alat ini tidak mencoba menjadi SaaS atau platform manajemen proyek; ia hanya melakukan satu hal: mengubah commit GitLab menjadi `.docx` laporan aktivitas bulanan sesuai template yang sudah ada.
- **Kesederhanaan konsep:** Ide ini bisa dijelaskan dalam satu kalimat yang jernih—mengambil commit harian dari GitLab, merangkumnya lewat Ollama lokal (`qwen3-coder:30b`), lalu mengisinya ke struktur `Oktober 2026 - New Template.docx` menggunakan Go.
- **Mulai dari hasil akhir yang nyata:** Bentuk keluaran sudah terdefinisi sangat jelas hingga ke detail format tanggal, judul kapital, URL aplikasi, bagian `Dampak`, identitas pelapor, dan tabel tanda tangan.

## Yang Bisa Membunuhnya (3 risiko teratas, paling berbahaya duluan)
1. **Sambungan rapuh antara output AI dan format template `.docx`:** Ada dua titik temu sistem yang rentan rusak: (a) model `qwen3-coder:30b` harus menghasilkan narasi bahasa Indonesia yang konsisten strukturnya di setiap tanggal, dan (b) kode Go harus menyisipkan hasil tersebut ke `Oktober 2026 - New Template.docx` tanpa merusak tata letak tabel, font, atau blok tanda tangan. Jika hasilnya berantakan dan pengguna tetap harus merapikan file Word secara manual, pengalaman produknya gagal.
2. **Konteks yang terpotong dan data yang tidak berasal dari commit:** Pembatasan maksimal 3 commit per tanggal dapat membuang pekerjaan penting pada hari yang sibuk, sehingga ringkasan terasa dangkal. Selain itu, format laporan membutuhkan `Url` aplikasi terkait (misalnya `https://dev-tangsel-hub.aplikasimu.my.id/`), padahal pesan commit GitLab biasanya tidak memuat URL deployment secara otomatis.
3. **Ketelitian pada bagian yang tidak terlihat (keamanan dan keandalan lokal):** Dalam Lensa Product, kualitas juga ditentukan oleh bagian yang tidak terlihat di hasil akhir. Token GitLab (`glpat-...`) yang sempat muncul di prompt awal menunjukkan risiko kebocoran rahasia jika tidak dipaksa menggunakan environment variable atau `.env`. Ditambah lagi, ketergantungan pada server Ollama lokal (`http://192.168.175.109:11434`) membuat alat tidak bisa berjalan jika pengguna berada di luar jaringan tersebut.

## Pertanyaan untuk Pendiri
1. Dari mana alat ini harus mengambil atau memetakan `Url` aplikasi untuk setiap aktivitas jika informasi tersebut tidak ada di pesan commit GitLab?
2. Bagaimana kriteria memilih "maksimal 3 commit per tanggal" jika dalam satu hari terdapat lebih dari 3 commit—apakah 3 terbaru, 3 terawal, atau berdasarkan besarnya perubahan?
3. Bagaimana pengalaman lima menit pertama saat menjalankan alat ini: apakah cukup satu perintah CLI dengan parameter bulan/tahun (dan cabang/repositori mana saja yang ditarik), serta apakah pengguna perlu meninjau draf teks sebelum dicetak ke `.docx`?

## Jika FUND IF: Syaratnya
- **Jaga keutuhan template `.docx` dari ujung ke ujung:** Gunakan pendekatan pengisian template langsung pada file `.docx` asli (mempertahankan gaya, tabel aktivitas, identitas, dan tabel tanda tangan) serta validasi output AI ke skema terstruktur sebelum ditulis ke dokumen.
- **Selesaikan sumber data yang hilang secara eksplisit:** Sediakan mekanisme pemetaan repositori/proyek ke `Url` aplikasi (misalnya lewat konfigurasi sederhana) dan aturan yang jelas untuk pemilihan 3 commit per tanggal.
- **Disiplin pada detail tersembunyi:** Wajibkan pembacaan token GitLab dan konfigurasi `OLLAMA_URL` / `OLLAMA_MODEL` dari environment variable (`.env`), tanpa pernah menyimpan token di kode sumber.
