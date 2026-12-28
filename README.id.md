# Gapura

**Panel server game dalam satu berkas.** Jalankan server Minecraft, Terraria, Factorio, dan lainnya di mesin Linux
milikmu sendiri, lalu urus semuanya dari browser: konsol, berkas, cadangan, jadwal, sampai akses untuk teman.
Tanpa Docker, tanpa PHP, tanpa server database. Root pun hanya kalau kamu mau.

![Daftar server di Gapura, tema gelap](docs/images/home-dark.png)

> **Ini versi alfa pertama.** Pakai dulu untuk server yang tidak apa-apa kalau hilang, dan simpan cadanganmu sendiri.
> Yang belum ada dan belum teruji kami tulis terang-terangan di bagian [Status](#status).

[English](README.md) · [Pemasangan](docs/install.md) · [Perbandingan dengan Pterodactyl dan Pelican](docs/comparison.md) · [Rencana](docs/roadmap.md)

Dokumentasi lengkap masih berbahasa Inggris. Antarmuka panelnya sudah tersedia dalam bahasa Indonesia.

## Coba dulu

Siapkan Linux, [Go](https://go.dev/dl/) 1.26.12 ke atas, [Node.js](https://nodejs.org) 22 ke atas, dan paket
`bubblewrap` supaya game tidak bisa menyentuh berkas pribadimu.

```sh
git clone https://github.com/0xDxTz/game-panel gapura && cd gapura
make build
./bin/gapura serve
```

Buka alamat yang muncul, masukkan kode penyiapan (setup code), pilih game. `Ctrl+C` menutup panelnya saja, game
tetap jalan, jadi hentikan dulu gamenya lewat panel. Semua data ada di `~/.local/share/gapura`.

Cuma ingin lihat-lihat? `cd web && npm ci && npm run dev:mock` menjalankan antarmukanya dengan panel tiruan langsung di
browser, tanpa server apa pun.

Rilis resmi belum ada. Begitu rilis pertama keluar, satu baris ini cukup. Ganti `sh` dengan `sudo sh` kalau ingin dipasang
sebagai layanan sistem:

```sh
curl -fsSL https://github.com/0xDxTz/game-panel/releases/latest/download/install.sh | sh
```

## Kenapa dibuat

Mau bikin server Minecraft buat main bareng teman, masa harus mulai dari memasang web server, database, dan Docker dulu?
Atau memberi akses root ke sebuah daemon? Padahal Linux sudah punya bekalnya: systemd bisa menjalankan server dan
membatasi memorinya, namespace bisa mengurungnya. Gapura tinggal menaruh panel di atasnya.

- **Satu program.** Panel, antarmuka web, database, dan node jadi satu berkas. Memperbarui berarti mengganti satu berkas.
- **Jalan sebagai pengguna biasa.** Root itu pilihan untuk isolasi yang lebih kuat, bukan syarat.
- **Node di balik router rumah.** Node yang menghubungi panel, jadi tidak perlu domain, sertifikat, atau port terbuka
  untuk itu. Cocok untuk koneksi yang kena CGNAT, asalkan pemain punya jalan sendiri ke port gamenya.
- **Pemain tidak ikut terputus.** Game tetap berjalan saat panel atau node dimulai ulang maupun diperbarui.
- **Jujur soal keamanan.** Setiap node melaporkan seberapa kuat ia bisa mengisolasi game, dan apa yang kurang.
- **Egg lama masih terpakai, sebagian besar.** Egg Pterodactyl dan Pelican bisa diimpor; yang tidak bisa dikonversi
  disebutkan satu per satu.

![Konsol server yang sedang berjalan](docs/images/console-dark.png)

## Cara kerjanya

```
 browser ─────────▶ ┌─────────┐ ◀── menghubungi ── node di rumah ──▶ game, game
                    │  panel  │
 klien SFTP ──────▶ └────┬────┘ ◀── menghubungi ── node di pusat data ──▶ game
                         │
                    node bawaan ──▶ game, game
```

`gapura serve` adalah panel yang sudah membawa satu node. `gapura node` menjadikan mesin lain sebagai node. Tiap game punya
unit systemd dan sandbox sendiri, ditemani proses kecil yang memegang konsolnya, jadi panel boleh mati tanpa membawa
game ikut mati. Pemain tersambung langsung ke game. Selengkapnya di [docs/architecture.md](docs/architecture.md).

## Status

Yang sudah jalan: memasang dan menjalankan server, konsol langsung, pengelola berkas dengan editor, SFTP dengan kata sandi atau
kunci SSH, cadangan lokal, jadwal, anggota dengan izin satuan, kuota agar pengguna bisa membuat server sendiri, database di
server MySQL atau MariaDB yang kamu sediakan, halaman status publik dan lencana untuk tiap server, tautan sekali pakai untuk
memilih kata sandi, login dua langkah, kunci API, catatan aktivitas, webhook, pesan ke Discord dan Telegram, banyak node,
bahasa Inggris dan Indonesia, tema terang dan gelap.

Yang belum ada:

- **Cadangan ke S3** atau ke tempat lain selain node itu sendiri.
- **Memindahkan server** dari satu node ke node lain.
- **Node Windows dan macOS.** Baru Linux, x86-64 atau arm64.

Yang perlu hati-hati:

- **Mode root belum teruji.** Sandbox yang lebih ketat untuk pemasangan lewat `sudo` sudah ditulis dan ditinjau, tetapi
  belum pernah jalan di mesin sungguhan. Pengujian otomatisnya sudah ada dan menunggu dijalankan pertama kali. Semua
  pengujian sejauh ini memakai mode pengguna biasa.
- **Belum semua game terverifikasi.** Ada lebih dari dua puluh templat. Panel menandai mana yang benar-benar sudah dipasang,
  dijalankan, dan dihentikan orang; sisanya mengikuti petunjuk pembuat game dan mungkin perlu perbaikan.
- **Bagian terbarunya hampir belum pernah dipakai.** Database sudah dicoba dengan MariaDB 11.8 dan MySQL 8.0; Telegram baru diuji
  dengan tiruan antarmukanya, belum dengan layanan aslinya.
- **Kodenya belum pernah diaudit.** Target kami tertulis di [model keamanan](docs/architecture.md#security-model).

Kalau kamu butuh salah satunya sekarang juga, [Pterodactyl](https://pterodactyl.io) dan [Pelican](https://pelican.dev) sudah
matang dan bagus. Di [perbandingan](docs/comparison.md) kami tulis di mana mereka lebih unggul.

## Ikut membantu

`make dev` menjalankan panel yang langsung berubah saat kodenya kamu ubah; [CONTRIBUTING.md](CONTRIBUTING.md) cuma satu halaman.
Awal yang bagus: uji templat yang belum terverifikasi, tidak perlu menulis kode sama sekali. Menambah game baru juga cukup
[satu berkas YAML](docs/templates.md). Issue berbahasa Indonesia boleh. Untuk celah keamanan, tolong
[laporkan secara tertutup](SECURITY.md).

## Lisensi

[MIT](LICENSE). Programnya juga memuat karya orang lain, antara lain font Plus Jakarta Sans dan JetBrains Mono (SIL Open Font License)
serta ikon Lucide (ISC). Lisensi mereka disertakan di setiap rilis dalam `THIRD_PARTY_NOTICES.txt`.

Gapura adalah gerbang di pintu masuk pekarangan Jawa atau Bali.
