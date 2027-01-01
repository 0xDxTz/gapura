<div align="center">

<img src="docs/images/logo.svg" width="72" alt="">

# Gapura

**Server game untuk teman-temanmu, di komputer yang sudah kamu punya.**

[![Rilis](https://img.shields.io/github/v/release/0xDxTz/gapura?color=dcb25a&label=rilis)](https://github.com/0xDxTz/gapura/releases)
[![CI](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/0xDxTz/gapura/actions/workflows/ci.yml)
![Linux, Windows, macOS](https://img.shields.io/badge/berjalan%20di-Linux%20%7C%20Windows%20%7C%20macOS-2f6f4f)
[![Lisensi MIT](https://img.shields.io/badge/lisensi-MIT-2f6f4f)](LICENSE)

[Situs](https://gapura.dxtz.dev/id/) · [Demo](https://gapura.dxtz.dev/demo/?lang=id) · [Dokumentasi](#dokumentasi) · [English](README.md)

</div>

Gapura adalah panel untuk server game. Pasang server dari browser, dan lihat kapan servernya sudah menyala. *Undang teman* menunjukkan cara masuk dari Wi-Fi yang sama atau
dari tempat lain, dan apa yang masih perlu dicek. Temanmu juga bisa ikut mengurus servernya, sesuai izin yang kamu berikan.

![Daftar server di Gapura](docs/images/home-dark.png)

> [!NOTE]
> Gapura masih versi alfa. Pakai untuk server yang tidak apa-apa kalau hilang, dan simpan cadanganmu sendiri.
> [Status proyek](docs/status.md) mencatat apa yang sudah dan belum teruji.

## Fitur

- **Ringan.** Panel, antarmuka web, dan databasenya jadi satu program. Tanpa Docker dan tanpa server database. Panel dan node v0.1.0 memakai [memori 30 MB](docs/benchmarks.md) saat menganggur, tanpa game yang berjalan; gamenya butuh memori sendiri.
- **Berjalan sebagai pengguna biasa.** Di Linux, pemasangnya mengurung tiap game di sandbox sendiri, dan lebih kuat kalau dipasang sebagai root. [Image Docker](docs/install.md#docker-nas-unraid-casaos-and-mac) tidak memisahkan game satu sama lain.
- **Undang teman.** Gapura menulis undangannya dan bisa meminta routermu membuka port. Undangan menunjukkan cara masuk, bukan memberi izin: server Minecraft baru menerima siapa pun yang
  punya alamatnya, kecuali *Hanya pemain yang diundang* dinyalakan.
- **Relay milikmu sendiri**, untuk rumah yang tidak bisa dijangkau dari internet, misalnya karena CGNAT. Kamu menjalankan sendiri [`gapura relay`](docs/relay.md) di mesin sewaan dengan alamat publik, yang mungkin
  berbayar. Tidak untuk Minecraft: Bedrock Edition.
- **Perlengkapan harian.** Konsol langsung, pengelola berkas dengan editor, SFTP, jadwal, cadangan di disk atau penyimpanan S3, serta database MySQL dan MariaDB.
- **Plugin dan mod** Minecraft: cari, pasang, dan perbarui dari Modrinth dan Hangar.
- **Server bisa tidur.** Kalau fitur tidur dinyalakan, server Minecraft: Java Edition berhenti saat sepi. Pemain pertama membangunkannya, dan mungkin perlu mencoba masuk sekali lagi.
- **Beberapa mesin.** Sambungkan komputer lain sebagai node. Node yang menghubungi panel, jadi tidak perlu domain atau port terbuka.
- **Pembaruan tanpa gangguan.** Game tetap berjalan saat panel dimulai ulang atau diperbarui. Dengan image Docker, game berhenti lalu menyala lagi.
- **Bisa dikelola bersama.** Anggota dengan izin satuan, kuota, login dua langkah, kunci API, catatan aktivitas, halaman status publik, dan webhook.

Pindah dari Pterodactyl atau Pelican? [Impor](docs/install.md#coming-from-pterodactyl-or-pelican) pengguna, server, berkas, dan sebagian besar egg.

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

## Pilihan lain

Kalau kamu butuh yang sudah terbukti bertahun-tahun, lihat [MCSManager](https://mcsmanager.com), [Crafty Controller](https://craftycontrol.com), atau
[PufferPanel](https://pufferpanel.com). Untuk usaha hosting dengan banyak pelanggan, [Pterodactyl](https://pterodactyl.io),
[Pelican](https://pelican.dev), dan [Calagopus](https://calagopus.com) lebih cocok. Di [perbandingan](docs/comparison.md) tertulis di mana masing-masing lebih unggul.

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
