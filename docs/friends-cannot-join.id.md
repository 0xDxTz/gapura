# Temanku tidak bisa masuk

[English](friends-cannot-join.md)

Ikuti dari atas ke bawah, dan berhenti begitu ketemu yang salah. *Undang teman* di halaman servermu sudah memeriksa sebagian, dan menunjukkan alamatnya, apa yang
ditekan di dalam game, serta apa yang menghalangi.

## 1. Bisa masuk dari Wi-Fi yang sama?

Minta seseorang di rumahmu mencoba dulu, dengan alamat di *Wi-Fi yang sama*. Perangkatnya harus di jaringan yang sama: bukan data seluler, bukan Wi-Fi tamu, dan tanpa VPN.

- **Di rumah pun tidak ada yang bisa masuk:** masalahnya ada di langkah 2 sampai 5, atau di firewall (langkah 6). Router belum perlu disentuh.
- **Di rumah bisa, tetapi temanmu di tempat lain tidak:** servernya beres, dan baru itu yang pasti. Alamat temanmu mungkin salah, edisi atau versinya berbeda, atau ia belum diizinkan. Periksa dulu
  langkah 3, 4, dan 5 bersamanya, baru setelah itu firewall dan router (langkah 6 sampai 8).

Jangan mencoba alamat untuk teman di tempat lain dari Wi-Fi rumahmu sendiri. Sebagian router menolaknya, padahal dari luar bisa. Untuk game yang ada di ponsel, pakai ponsel dengan
data seluler. Selain itu, minta satu teman mencoba.

## 2. Servernya sudah menyala?

Di halamannya harus tertulis *Berjalan*. Artinya game melaporkan sudah siap, bukan bahwa orang lain bisa mencapainya. Kalau berhenti lagi, alasannya ada di konsol. Komputer yang tidur
membuat servernya ikut berhenti.

## 3. Alamat dan port

- Teman di tempat lain butuh alamat di *Di tempat lain*. Alamat yang diawali `192.168.`, `10.`, atau `172.16.` sampai `172.31.` hanya berlaku di rumahmu.
- Angka setelah titik dua adalah port. Di Minecraft untuk ponsel, port punya kolom sendiri, dan angka yang sudah ada di situ bisa jadi salah.
- Alamat internet rumah biasanya berganti dari waktu ke waktu. Kalau minggu lalu masih bisa, cek apakah alamatnya sudah berubah.

## 4. Edisi dan versi

- **Java Edition dan Bedrock Edition tidak bisa main bersama** begitu saja. Java berjalan di komputer. Bedrock berjalan di ponsel, tablet, konsol, dan sebagai “Minecraft for Windows”. Masing-masing
  butuh jenis server sendiri.
- **Xbox, PlayStation, dan Switch** tidak punya kolom untuk mengisi alamat. Pakai ponsel, tablet, atau Windows.
- **Versinya harus sama.** Setelah gamenya diperbarui, pasang ulang server lewat *Pengaturan* supaya ikut diperbarui; dunianya tetap ada. Buat cadangan dulu.
- Kalau memakai mod, pemain sering kali butuh mod yang sama.

## 5. Mereka diizinkan masuk?

Undangan menunjukkan cara masuk, bukan memberi izin.

- **Minecraft:** kalau *Hanya pemain yang diundang* menyala, tambahkan tiap pemain lewat konsol: `whitelist add NAMA` untuk Java, `allowlist add NAMA` untuk Bedrock. Kalau mati, dan begitulah
  bawaan server baru, siapa pun yang punya alamatnya bisa masuk. Nyalakan sebelum servermu dibuka ke internet.
- **Akun:** kalau *Periksa akun Minecraft* atau *Periksa akun Xbox* menyala, mereka harus login dengan akunnya sendiri.
- **Game lain** mungkin meminta kata sandi yang ada di pengaturan server.
- Mungkin juga semua tempat sudah terisi, atau pemainnya diblokir.

**Apa pesan game di tempat temanmu?** Kalau pesannya menyebut versi, daftar pemain yang diundang, akun, atau kata sandi, berarti ia sudah sampai ke server: jawabannya ada di langkah 4 atau 5, dan
firewall serta router tidak bermasalah. Kalau pesannya hanya bilang server tidak menjawab, dan langkah 3 sampai 5 sudah benar, lanjutkan.

## 6. Firewall

Komputer tempat server berjalan harus meloloskan gamenya, dan Gapura tidak pernah mengubah firewall.

- **Windows** bertanya saat game pertama kali menyala. Kalau tidak pernah ditanya, atau jawabannya dulu tidak, izinkan programnya di Windows Defender Firewall; untuk Minecraft: Java Edition
  namanya `java.exe`. Cek juga apakah Windows menganggap Wi-Fi rumahmu sebagai jaringan publik.
- **Linux:** [port yang mana, dan caranya dengan `ufw`](install.md#ports-and-firewall) (bahasa Inggris).
- **Mesin sewaan** sering punya firewall kedua di situs penyedianya. Di sana tidak ada router rumah: isi alamat publiknya di *Node*, dan kamu selesai di langkah ini.

Minecraft: Bedrock Edition butuh TCP **dan** UDP di portnya.

## 7. Router

Di rumah, router menahan semua orang dari luar sampai diatur lain. Di *Undang teman*, biarkan Gapura membuka portnya; untuk itu router harus mendukung UPnP atau NAT-PMP. Atau teruskan
portnya sendiri ke komputer tempat server berjalan. [Selengkapnya](install.md#friends-from-the-internet) (bahasa Inggris)

**Bedrock Edition butuh satu hal lagi:** isi alamat publik routermu di *Alamat IP publik* di pengaturan server, lalu mulai ulang. Tanpa itu, teman bisa mencapai servernya tetapi tetap
tidak bisa masuk.

## 8. Kalau routernya pun tidak punya alamat publik

Banyak penyedia internet, dan hampir semua operator seluler, memakai satu alamat publik untuk banyak pelanggan. Namanya CGNAT. Membuka port tidak membantu. *Undang teman* memberi tahu kalau router
melaporkannya. Kamu juga bisa membandingkan: kalau alamat internet di router (“WAN IP”) berbeda dengan yang ditunjukkan situs pengecek IP, kamu ada di balik CGNAT, atau di balik
router kedua.

Yang masih bisa dilakukan, dari yang paling sederhana:

| | Java Edition | Bedrock Edition |
|---|---|---|
| **Minta alamat IPv4 publik ke penyedia internet.** Ada yang gratis, ada yang berbayar | bisa | bisa |
| **[Tunnel](tunnels.md)**, layanan pihak lain yang meneruskan pemain | bisa | tidak |
| **[Relay milikmu sendiri](relay.md)**, di mesin sewaan dengan alamat publik, yang mungkin berbayar | bisa | tidak |
| **Servernya sendiri di mesin sewaan**, [disambungkan sebagai node](install.md#adding-a-node) | bisa | bisa |

Bedrock mengarahkan pemain ke alamatnya sendiri, dan relay tidak bisa meneruskannya. [Penjelasannya](relay.md#what-does-not-work). Untuk game lain, lihat
[apa saja yang sudah diuji](status.md#games).

## Masih buntu?

Buka [issue](https://github.com/0xDxTz/gapura/issues), boleh dalam bahasa Indonesia. Tulis gamenya, versinya, sistem komputermu, di langkah mana berhentinya, dan apa pesan game di tempat temanmu. Jangan
sertakan alamat dan nama.
