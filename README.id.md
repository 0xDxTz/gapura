<div align="center">

<img src="docs/images/logo.svg" width="72" alt="">

# Gapura

**Gerbang ke semua server game-mu.**

[![Rilis](https://img.shields.io/github/v/release/0xDxTz/gapura?color=dcb25a&label=rilis)](https://github.com/0xDxTz/gapura/releases)
[![CI](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml)
![Linux, Windows, macOS](https://img.shields.io/badge/berjalan%20di-Linux%20%7C%20Windows%20%7C%20macOS-2f6f4f)
[![Lisensi MIT](https://img.shields.io/badge/lisensi-MIT-2f6f4f)](LICENSE)

[Situs](https://gapura.dxtz.dev/id/) · [Demo](https://gapura.dxtz.dev/demo/?lang=id) · [Dokumentasi](#dokumentasi) · [English](README.md)

</div>

Gapura adalah panel lengkap untuk Minecraft, Valheim, Terraria, dan game lain: konsol, berkas, cadangan, jadwal, dan izin tim untuk semua mesinmu, dalam satu program. Gapura berjalan di VPS, server
rumah, atau PC-mu, tanpa memerlukan Docker, PHP, atau server database. Pindah dari Pterodactyl atau Pelican? [Bawa pengguna, server, egg, dan berkasmu](docs/install.md#coming-from-pterodactyl-or-pelican).

![Halaman server Minecraft di Gapura: konsol, prosesor, memori, dan pemain](docs/images/panel-id.webp)

> [!NOTE]
> Gapura masih alfa, dan kodenya belum diaudit pihak luar. Simpan cadangan untuk data yang penting.
> [Status proyek](docs/status.md) mencatat apa yang sudah dan belum teruji.

## Yang membedakannya

- **Satu program.** Panel, antarmuka web, database, dan node jadi satu, tanpa PHP, Redis, atau server database yang harus dirawat. Saat menganggur tanpa game yang berjalan, panel dan node memakai
  [memori 34 MB](docs/benchmarks.md); Pterodactyl 284 MB, belum termasuk Docker. Saat satu server Minecraft berjalan dan satu orang membuka konsolnya, semuanya di luar game memakai 47 MB, sedangkan Pterodactyl bersama Docker 508 MB (v0.3.0, Januari 2027).
- **Sandbox untuk setiap game, tanpa memerlukan Docker atau root.** Di Linux, pemasangnya mengurung tiap game dengan bubblewrap, atau dengan systemd dan user id per server jika dipasang sebagai root.
  [Image Docker](docs/install.md#docker-nas-unraid-casaos-and-mac) yang opsional tidak memisahkan game satu sama lain.
- **Node tanpa port terbuka.** Setiap node menghubungi panel, jadi VPS, server rumah, dan PC bergabung dengan cara yang sama, juga di balik CGNAT. Pemain terhubung langsung ke gamenya.
- **Linux, Windows, dan macOS.** Semua templat di Linux, Minecraft di dua lainnya. [Apa yang berjalan di mana](#apa-yang-berjalan-di-mana)
- **Impor dari Pterodactyl dan Pelican.** Pengguna, server, berkas, dan sebagian besar egg, setelah rencana yang bisa kamu baca dulu.

## Fitur

- **Pengelolaan harian.** Konsol langsung, pengelola berkas dengan editor, SFTP, jadwal, cadangan di node atau penyimpanan S3, serta basis data MySQL dan MariaDB.
- **Tim.** Anggota dengan izin satuan, kuota, login dua langkah, catatan aktivitas, kunci API, dan webhook.
- **Plugin dan mod** Minecraft: cari, pasang, dan perbarui dari Modrinth dan Hangar.
- **Server yang bisa tidur.** Jika fitur tidur dinyalakan, server Minecraft: Java Edition berhenti saat tidak ada pemain. Pemain pertama membangunkannya, dan mungkin perlu mencoba lagi.
- **Halaman status publik** untuk tiap server, lengkap dengan lencana untuk situs lain.
- **Undangan.** Gapura menulis pesannya dan bisa meminta routermu membuka port. Undangan menunjukkan cara masuk, bukan memberi izin: server Minecraft baru menerima siapa pun yang punya alamatnya, kecuali
  *Hanya pemain yang diundang* dinyalakan.
- **Relay milikmu sendiri**, untuk mesin yang tidak bisa dijangkau dari internet. Kamu menjalankan sendiri [`gapura relay`](docs/relay.md) di mesin sewaan dengan alamat publik, yang mungkin berbayar. Tidak
  untuk Minecraft: Bedrock Edition.
- **Pembaruan.** Game tetap berjalan saat panel dimulai ulang atau diperbarui. Dengan image Docker, game berhenti lalu menyala lagi.

## Pemasangan

Setiap perintah mengunduh [rilis terbaru](https://github.com/0xDxTz/gapura/releases/latest), memeriksa checksum-nya, lalu menyalakan panel.
Panduan lengkapnya masih berbahasa Inggris; panelnya sendiri sudah berbahasa Indonesia.

### Windows 10 dan 11

Buka **PowerShell**, bukan sebagai administrator, lalu jalankan:

```powershell
irm https://github.com/0xDxTz/gapura/releases/latest/download/install.ps1 | iex
```

Panelnya terbuka di browser. Setelah itu *Gapura* ada di menu Start. [Rincian dan pilihan lain](docs/install.md#windows)

### macOS

Buka **Terminal**, lalu jalankan tanpa `sudo`:

```sh
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh
```

[Rincian dan pilihan lain](docs/install.md#macos)

### Linux

```sh
# untuk akunmu sendiri; butuh paket bubblewrap
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sh

# atau untuk seluruh sistem, dengan isolasi yang lebih kuat
curl -fsSL https://github.com/0xDxTz/gapura/releases/latest/download/install.sh | sudo sh
```

Untuk x86-64 dan arm64, dengan systemd. Di Ubuntu 23.10 ke atas, bubblewrap juga butuh [sebuah profil](docs/install.md#normal-user-or-root).
[Rincian dan pilihan lain](docs/install.md#one-machine)

### Docker

Ada image opsional untuk NAS dan mesin tanpa systemd. [Cara memakainya, dan isolasi apa yang hilang](docs/install.md#docker-nas-unraid-casaos-and-mac)

### Setelah terpasang

1. Buka alamat yang ditampilkan pemasang, `http://localhost:8420` di komputermu sendiri, lalu masukkan kode penyiapannya.
2. Buat akunmu.
3. Klik *Buat server*, pilih game, lalu kirim teks di *Undang teman* ke teman-temanmu.

Ada yang tidak bisa masuk? [Temanku tidak bisa masuk](docs/friends-cannot-join.id.md) memandumu langkah demi langkah.

## Apa yang berjalan di mana

Pilihan terbanyak ada di Linux x86-64. Di ARM64 tergantung gamenya. Windows menjalankan Minecraft, Java dan Bedrock Edition; macOS hanya Java Edition.

| | Linux | Windows | macOS |
|---|---|---|---|
| Minecraft: Java Edition, dengan Paper, Fabric, Forge, dan lainnya | ya | ya | ya |
| Minecraft: Bedrock Edition | x86-64 | ya | tidak |
| Valheim, Terraria, Palworld, Factorio, Rust, dan [lainnya](templates) | ya, kebanyakan hanya x86-64 | tidak | tidak |
| Programmu sendiri, dengan templat *Custom command* | ya | ya | ya |
| Tiap game di sandbox sendiri | ya, kecuali di Docker | **tidak** | **tidak** |
| Batas memori tiap server | ya | ya | tidak |

Tidak semua game diuji sejauh yang sama. Di Minecraft, Terraria, dan Luanti, klien uji kami sudah ada di dalam dunianya; kebanyakan yang lain baru menjawab, dan beberapa belum pernah dicoba.
[Sejauh mana tiap game diuji](docs/status.md#games) (bahasa Inggris)

Di Windows dan macOS, game berjalan dengan hak akses akunmu. Pasang plugin hanya dari sumber tepercaya, dan beri akses hanya ke orang yang kamu percaya.

## Cara kerjanya

```mermaid
flowchart LR
  A["Browser atau klien SFTP"] --> P["Panel"]
  P --- L["Node bawaan"] --> G["Game di komputer ini"]
  P <-- "node menghubungi panel" --> N["Node di tempat lain"] --> H["Game di komputer itu"]
```

Pemain tersambung langsung ke gamenya. `gapura serve` menjalankan panel beserta node bawaannya, dan itu cukup untuk satu komputer. Dengan `gapura serve --no-local-node` dan
`gapura node`, keduanya berjalan di mesin yang berbeda. [Arsitektur](docs/architecture.md)

## Perbandingan

[Gapura di samping Pterodactyl, Pelican, Calagopus, PufferPanel, MCSManager, dan Crafty Controller](docs/comparison.md) (bahasa Inggris): apa yang dibutuhkan masing-masing, cara mengisolasi game, cara node
terhubung, hasil pengukuran, dan apa yang belum ada di Gapura.

## Dokumentasi

Berbahasa Inggris, kecuali yang pertama.

| | |
|---|---|
| [Temanku tidak bisa masuk](docs/friends-cannot-join.id.md) | apa saja yang perlu dicek, berurutan |
| [Pemasangan dan perawatan](docs/install.md) | semua sistem, node, HTTPS, pembaruan, cadangan, pemecahan masalah |
| [Relay](docs/relay.md) | supaya teman bisa masuk saat koneksimu tidak bisa dijangkau, lewat mesin yang kamu sewa |
| [Templat game](docs/templates.md) | menambah game dengan satu berkas YAML |
| [Arsitektur](docs/architecture.md) | susunan bagiannya, model keamanan, API HTTP |
| [Peristiwa](docs/events.md) | webhook dan catatan aktivitas |
| [Status](docs/status.md) · [Rencana](docs/roadmap.md) · [Catatan perubahan](CHANGELOG.md) | yang teruji, yang direncanakan, dan yang baru |

Ada yang tidak jalan? *Laporkan masalah* di panel, atau `gapura report`, menulis teks tanpa data pribadi untuk [sebuah issue](https://github.com/0xDxTz/gapura/issues/new/choose).

## Ikut membantu

Bantuan sekecil apa pun berguna, dan banyak yang tidak perlu menulis kode: mencoba templat game, menerjemahkan antarmuka, atau mengabarkan hasil
pemasangan di sistemmu. Mulai dari [issue untuk pemula](https://github.com/0xDxTz/gapura/labels/good%20first%20issue) dan
[CONTRIBUTING.md](CONTRIBUTING.md). Issue berbahasa Indonesia dipersilakan.

<details>
<summary>Membangun dari kode sumber</summary>

Siapkan [Go](https://go.dev/dl/) 1.26.12 dan [Node.js](https://nodejs.org) 22, atau yang lebih baru.

```sh
git clone https://github.com/0xDxTz/gapura && cd gapura
make build
./bin/gapura serve
```

`make dev` menjalankan panel yang langsung berubah saat kodenya diubah. `Ctrl+C` menutup panel tetapi tidak menghentikan game; hentikan dulu gamenya lewat panel.

</details>

Untuk celah keamanan, [laporkan secara tertutup](SECURITY.md), jangan lewat issue.

Sebagian besar kodenya ditulis dengan agen AI, dengan arahan satu orang. Pengujian, benchmark, dan daftar yang belum teruji dibuka semua
supaya siapa pun bisa memeriksa hasilnya.

## Lisensi

[MIT](LICENSE). Lisensi perangkat lunak yang disertakan ada di setiap rilis, dalam `THIRD_PARTY_NOTICES.txt`.

*Gapura* adalah gerbang di pintu masuk pekarangan Jawa atau Bali.
