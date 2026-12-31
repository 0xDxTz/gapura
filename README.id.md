# Gapura

[![CI](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/0xDxTz/gapura)](https://github.com/0xDxTz/gapura/releases)
[![MIT](https://img.shields.io/badge/licence-MIT-dcb25a)](LICENSE)

**Server game untuk teman-temanmu, di komputer yang sudah kamu punya.** Pilih Minecraft, Terraria, Valheim, atau game lain, lalu
Gapura memasang servernya dan menjaganya tetap menyala. Kamu mengurusnya lewat halaman web, lengkap dengan konsol, berkas, cadangan, dan jadwal,
dan temanmu bisa ikut membantu.

Isinya satu berkas, dengan memori 30 MB [saat menganggur](docs/benchmarks.md). Tidak perlu Docker atau root, dan server Minecraft bisa tidur
saat tidak ada yang bermain.

**Berjalan di** Linux untuk semua game. Baru: Minecraft di [Windows](docs/install.md#windows) dan [macOS](docs/install.md#macos), di sana tanpa isolasi.

![Daftar server di Gapura, tema gelap](docs/images/home-dark.png)

> **Ini versi alfa pertama.** Pakai dulu untuk server yang tidak apa-apa kalau hilang, dan simpan cadanganmu sendiri.
> Yang belum ada dan belum teruji kami tulis terang-terangan di bagian [Status](#status).

[Situs](https://gapura.dxtz.dev/id/) · [English](README.md) · [Pemasangan](docs/install.md) · [Perbandingan dengan yang lain](docs/comparison.md) · [Rencana](docs/roadmap.md)

Dokumentasi lengkap masih berbahasa Inggris. Antarmuka panelnya sudah tersedia dalam bahasa Indonesia.

## Coba dulu

**Langsung di browser, tanpa memasang apa pun:** [demonya](https://gapura.dxtz.dev/demo/?lang=id) adalah antarmuka aslinya dengan server rekaan.

**Di mesinmu sendiri:** Linux dengan systemd, x86-64 atau arm64, dan paket `bubblewrap` supaya game tidak bisa menyentuh berkas
pribadimu. Di Ubuntu 24.04, paket itu juga butuh [sebuah profil](docs/install.md#normal-user-or-root).

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh
```

Ganti `sh` dengan `sudo sh` untuk memasangnya sebagai layanan sistem; isolasi gamenya lebih kuat. Buka alamat yang muncul, masukkan
kode penyiapan (setup code), pilih game. `sh -s -- --dry-run` menunjukkan dulu apa yang akan dilakukannya.

**Di NAS, atau di Docker:** ada [image yang bisa dipakai](docs/install.md#docker-nas-unraid-casaos-and-mac). Isolasi gamenya lebih lemah, jadi pakai pemasang biasa kalau bisa.

<details>
<summary>Dari kode sumber</summary>

Siapkan [Go](https://go.dev/dl/) 1.26.12 dan [Node.js](https://nodejs.org) 22, atau yang lebih baru.

```sh
git clone https://github.com/0xDxTz/gapura && cd gapura
make build
./bin/gapura serve
```

`Ctrl+C` menutup panelnya saja, game tetap jalan, jadi hentikan dulu gamenya lewat panel. Semua data ada di `~/.local/share/gapura`.

</details>

## Kenapa dibuat

Mau bikin server Minecraft buat main bareng teman, masa harus mulai dari memasang web server, database, dan Docker dulu?
Atau memberi akses root ke sebuah daemon? Padahal Linux sudah punya bekalnya: systemd bisa menjalankan server dan
membatasi memorinya, namespace bisa mengurungnya. Gapura tinggal menaruh panel di atasnya.

- **Satu program.** Panel, antarmuka web, database, dan node jadi satu berkas. Memperbarui berarti mengganti satu berkas.
- **Jalan sebagai pengguna biasa.** Root itu pilihan untuk isolasi yang lebih kuat, bukan syarat.
- **Node di balik router rumah.** Node yang menghubungi panel, jadi tidak perlu domain, sertifikat, atau port terbuka
  untuk itu. Cocok untuk koneksi yang kena CGNAT, dan [relay](docs/relay.md) milikmu sendiri bisa mengantar pemain ke gamenya.
- **Teman bisa masuk.** *Undang teman* menuliskan pesan yang siap dikirim, dan bisa meminta routermu membuka port gamenya. Fitur ini baru: sudah dicoba di satu router sungguhan (MikroTik, UPnP) dan satu router tiruan.
- **Pemain tidak ikut terputus.** Game tetap berjalan saat panel atau node dimulai ulang maupun diperbarui.
- **Jujur soal keamanan.** Setiap node melaporkan seberapa kuat ia bisa mengisolasi game, dan apa yang kurang.
- **Egg lama masih terpakai, sebagian besar.** Egg Pterodactyl dan Pelican bisa diimpor; yang tidak bisa dikonversi
  disebutkan satu per satu.

![Konsol server yang sedang berjalan](docs/images/console-dark.png)

| Plugin dari Modrinth dan Hangar | Halaman publik sebuah server |
|---|---|
| ![Daftar plugin terpasang, pembaruan, dan sakelarnya](docs/images/plugins-dark.png) | ![Halaman status dengan emblem, pemain, dan alamat](docs/images/status-dark.png) |

## Cara kerjanya

```
 browser ─────────▶ ┌─────────┐ ◀── menghubungi ── node di rumah ──▶ game, game
                    │  panel  │
 klien SFTP ──────▶ └────┬────┘ ◀── menghubungi ── node di pusat data ──▶ game
                         │
                    node bawaan ──▶ game, game
```

`gapura serve` adalah panel yang sudah membawa satu node, semuanya di satu mesin. Keduanya juga bisa dipisah: `gapura serve --no-local-node` hanya
panelnya, dan `gapura node` menjadikan mesin lain sebagai node. Tiap game punya
unit systemd dan sandbox sendiri, ditemani proses kecil yang memegang konsolnya, jadi panel boleh mati tanpa membawa
game ikut mati. Pemain tersambung langsung ke game. Selengkapnya di [docs/architecture.md](docs/architecture.md).

## Status

Yang sudah jalan:

- **Server.** Pasang dan jalankan, konsol langsung, pengelola berkas dengan editor, SFTP dengan kata sandi atau kunci SSH, jadwal, sampai
  memindahkan server ke node lain. Server Minecraft: Java Edition bisa tidur saat sepi dan bangun begitu ada yang masuk;
  pemain pertama itu diminta masuk lagi sebentar kemudian.
- **Plugin dan mod** Minecraft: cari, pasang, dan perbarui dari Modrinth dan Hangar.
- **Cadangan** di node atau di penyimpanan yang kompatibel dengan S3.
- **Database** untuk server, di server MySQL atau MariaDB yang kamu sediakan.
- **Orang lain.** Anggota dengan izin satuan, kuota agar pengguna bisa membuat server sendiri, login dua langkah, kunci API, catatan aktivitas.
- **Kabar ke luar.** Halaman status publik dan lencana untuk tiap server, webhook, pesan ke Discord dan Telegram.
- **Pindahan.** Ambil pengguna, server, dan berkas dari panel Pterodactyl atau Pelican yang masih menyala.

Antarmukanya berbahasa Indonesia dan Inggris, dengan tema terang dan gelap.

Yang tidak ada: ekstensi untuk panel, login dengan passkey atau OAuth, dan jaringan terpisah untuk tiap game.
Untuk saat ini Gapura butuh Linux, x86-64 atau arm64.

Semuanya masih baru, dan baru dicoba sejauh ini:

| | Sudah dicoba dengan | Belum |
|---|---|---|
| Tanpa root | dicoba langsung di Ubuntu 24.04, dengan profil bubblewrap yang [dibutuhkan Ubuntu](docs/install.md) | distribusi lain |
| Mode root | pengujian otomatis di Ubuntu 24.04 dan 26.04: isolasi, batas sumber daya, pembaruan saat game berjalan | distribusi lain, pemakaian berbulan-bulan |
| Image Docker | x86-64 di Ubuntu 24.04, dengan Luanti dan Minecraft (Paper) | arm64, sistem NAS, Mac, game dari Steam |
| arm64 | node di server sewaan dengan Ubuntu 24.04, tanpa root, menjalankan Minecraft (Paper) dan Luanti | isolasi game dan mode root di sana |
| Game | pemasangan sungguhan; panel menandai templat yang lulus, sekarang sudah sebagian besar | templat tanpa tanda, yang mengikuti petunjuk pembuat game dan mungkin perlu perbaikan |
| Cadangan di S3 | MinIO | AWS, Cloudflare R2, Backblaze |
| Database | MariaDB 10.11 dan 11.8, MySQL 8.0 dan 8.4 | |
| Memindahkan server | dua node di satu mesin, diputus di setiap langkahnya; laptop dan server sewaan, x86-64 dan arm64, lewat koneksi yang sering tersendat. Pemindahan yang terputus diulang dari awal | server berukuran puluhan GB lewat koneksi seperti itu |
| Impor | Pterodactyl 1.15.3 dan 2.0.0, Pelican 1.0.1, dengan tiruan perangkat lunak node-nya | instalasi utuh yang sudah lama dipakai |
| Server tidur | Minecraft: Java Edition | di belakang proxy seperti Velocity |
| Telegram | tiruan antarmukanya | layanan aslinya |

**Kodenya belum pernah diaudit.** Target kami tertulis di [model keamanan](docs/architecture.md#security-model).

Kalau kamu butuh yang sudah terbukti, atau komputermu memakai Windows, lihat [MCSManager](https://mcsmanager.com) dan
[Crafty Controller](https://craftycontrol.com). [PufferPanel](https://pufferpanel.com) juga satu program untuk Linux seperti Gapura, dan jauh lebih lama ada.
[Pterodactyl](https://pterodactyl.io), [Pelican](https://pelican.dev), dan [Calagopus](https://calagopus.com) dibuat untuk banyak server, dengan tiap game di kontainer. Di
[perbandingan](docs/comparison.md) kami tulis di mana mereka lebih unggul, dan untuk tiga yang terakhir [bebannya saat menganggur](docs/benchmarks.md) sudah kami ukur.

## Ikut membantu

`make dev` menjalankan panel yang langsung berubah saat kodenya kamu ubah; [CONTRIBUTING.md](CONTRIBUTING.md) cuma satu halaman.
Awal yang bagus: uji templat yang belum terverifikasi, tidak perlu menulis kode sama sekali. Menambah game baru juga cukup
[satu berkas YAML](docs/templates.md). Issue berbahasa Indonesia boleh. Untuk celah keamanan, tolong
[laporkan secara tertutup](SECURITY.md).

Sebagian besar kodenya ditulis dengan agen AI, dengan arahan satu orang. Itu satu alasan lagi mengapa pengujian,
[benchmark](docs/benchmarks.md), dan daftar yang belum teruji kami buka semua. Kalau kamu mau ikut memeriksa kodenya, silakan.

## Lisensi

[MIT](LICENSE). Programnya juga memuat karya orang lain, antara lain font Plus Jakarta Sans dan JetBrains Mono (SIL Open Font License)
serta ikon Lucide (ISC). Lisensi mereka disertakan di setiap rilis dalam `THIRD_PARTY_NOTICES.txt`.

Gapura adalah gerbang di pintu masuk pekarangan Jawa atau Bali.
