/**
 * What the panel and its nodes answer, as it stands in the Go code, for the
 * sentences people meet in daily use. They always speak English, because
 * scripts and logs read them too; whatever is missing here is shown as it came.
 * `%d`, `%s` and `%q` match what Go filled in, `{1}` is the first of them.
 */
export const server: Record<string, string> = {
  'Check the highlighted fields.': 'Periksa isian yang ditandai.',
  'Something went wrong on the panel. The log has details.': 'Ada yang salah di panel. Rinciannya ada di log.',
  'Sign in to continue.': 'Masuk untuk melanjutkan.',
  'Too many attempts. Wait a minute and try again.': 'Terlalu banyak percobaan. Tunggu semenit, lalu coba lagi.',
  'Only an admin can do this.': 'Hanya admin yang bisa melakukan ini.',
  'Minecraft: Bedrock Edition cannot be played through a relay.': 'Minecraft: Bedrock Edition tidak bisa dimainkan lewat relay.',
  'You need the %q permission on this server.': 'Kamu perlu izin {1} di server ini.',
  'Node %q is not connected.': 'Node {1} tidak tersambung.',

  // names and other fields
  'Enter a name.': 'Isi namanya.',
  'Use at most 64 characters.': 'Paling banyak 64 karakter.',
  'Use at most 1000 characters.': 'Paling banyak 1000 karakter.',
  'Use one line of plain text.': 'Pakai satu baris teks biasa.',
  'Leave out the invisible characters that change the direction of text.':
    'Buang karakter tak terlihat yang mengubah arah teks.',
  'Use 2 to 32 letters, digits, dots, dashes or underscores, starting with a letter or digit.':
    'Pakai 2 sampai 32 huruf, angka, titik, tanda hubung, atau garis bawah, diawali huruf atau angka.',
  'This is not an email address.': 'Ini bukan alamat email.',
  'Already in use.': 'Sudah dipakai.',
  'Use at least 10 characters.': 'Paling sedikit 10 karakter.',
  'Another node already has this name.': 'Sudah ada node dengan nama ini.',
  'Enter the host name or IP address players connect to, without a port.':
    'Isi nama host atau alamat IP yang dituju pemain, tanpa port.',
  'Enter a host name or IP address, with a port if it needs one: play.example.com:25565. An IPv6 address goes in brackets.':
    'Isi nama host atau alamat IP, dengan port kalau perlu: play.example.com:25565. Alamat IPv6 ditulis dalam kurung siku.',
  'This address only leads back to the computer it is typed on. Enter the one that friends use.':
    'Alamat ini hanya mengarah ke komputer yang dipakai mengetiknya. Isi alamat yang dipakai teman.',
  'A port is a number from 1 to 65535.': 'Port adalah angka dari 1 sampai 65535.',
  'Must be between the first port and 65535.': 'Harus di antara port pertama dan 65535.',
  'Must be at least %d MB.': 'Paling sedikit {1} MB.',
  'Must be 0 (no limit) or more.': 'Harus 0 (tanpa batas) atau lebih.',
  'Must be 0 (no limit) or at least 5. 100 is one core.': 'Harus 0 (tanpa batas) atau paling sedikit 5. 100 berarti satu inti.',
  'Must be a complete http:// or https:// address.': 'Harus alamat http:// atau https:// yang lengkap.',
  'Private addresses are not allowed on this panel.': 'Panel ini tidak mengizinkan alamat privat.',
  'This date never comes.': 'Tanggal ini tidak pernah tiba.',

  'This is required.': 'Ini wajib diisi.',
  'You need to accept this to continue.': 'Kamu harus menyetujui ini untuk melanjutkan.',
  'This does not have the expected format.': 'Bentuknya tidak sesuai.',
  'This is too long.': 'Ini terlalu panjang.',
  'This must be a single line.': 'Ini harus satu baris.',
  'This must be a whole number.': 'Ini harus bilangan bulat.',
  'This must be at least %d%s.': 'Paling sedikit {1}{2}.',
  'This must be at most %d%s.': 'Paling banyak {1}{2}.',
  'This must be between %d and %d%s.': 'Harus di antara {1} dan {2}{3}.',

  // signing in and accounts
  'That username and password do not match.': 'Nama pengguna dan kata sandinya tidak cocok.',
  'That code is wrong or was already used. Wait for the next one.': 'Kode itu salah atau sudah dipakai. Tunggu kode berikutnya.',
  'That code is not right. Check that the clock of your phone is set automatically.':
    'Kode itu salah. Pastikan jam ponselmu disetel otomatis.',
  'Not the current code.': 'Bukan kode yang berlaku sekarang.',
  'Not the code from the log.': 'Bukan kode dari log.',
  'Not your current password.': 'Bukan kata sandimu sekarang.',
  'Your current password is not right.': 'Kata sandimu sekarang salah.',
  'This account is suspended. Ask an admin.': 'Akun ini ditangguhkan. Hubungi admin.',
  'The setup code is not right. It is printed in the log each time the panel starts.':
    'Kode penyiapan salah. Kode itu dicetak di log setiap kali panel dijalankan.',
  'This is the last active admin. Make someone else an admin first.':
    'Ini admin aktif terakhir. Jadikan orang lain admin dulu.',
  'This user still owns servers. Delete them or give them to someone else first.':
    'Pengguna ini masih punya server. Hapus atau serahkan dulu ke orang lain.',
  'Nobody here has this username or email.': 'Tidak ada yang memakai nama pengguna atau email ini.',
  'No such user.': 'Pengguna ini tidak ada.',

  // creating and running servers
  'This account may not create servers. Ask an admin.': 'Akun ini tidak boleh membuat server. Hubungi admin.',
  "The owner's quota is %d %s in total; this would need %d.": 'Kuota pemilik seluruhnya {1} {2}; ini butuh {3}.',
  "The owner's quota is %d %s in total, so this server needs a limit too.":
    'Kuota pemilik seluruhnya {1} {2}, jadi server ini juga perlu batas.',
  'No node is connected, so there is nowhere to put a server.': 'Tidak ada node yang tersambung, jadi server tidak punya tempat.',
  'No connected node has %d MB of memory (and the disk space) free for this. Use less, or let an admin choose the node.':
    'Tidak ada node tersambung yang punya memori {1} MB (dan ruang disk) untuk ini. Kurangi, atau minta admin memilih node.',
  'The node has no free port left between %d and %d.': 'Node ini tidak punya port kosong lagi di antara {1} dan {2}.',
  'This server is suspended. Only an admin can lift that.': 'Server ini ditangguhkan. Hanya admin yang bisa melepasnya.',
  'This server is not installed yet. Reinstall it first.': 'Server ini belum terpasang. Pasang ulang dulu.',
  'The server is suspended.': 'Server ini ditangguhkan.',
  'The server is already running.': 'Server ini sudah berjalan.',
  'The server is not running.': 'Server ini tidak berjalan.',
  'The server is already stopping.': 'Server ini sedang berhenti.',
  'The server is still stopping. Use restart to start it afterwards.':
    'Server masih berhenti. Pakai mulai ulang agar berjalan lagi sesudahnya.',
  'The server is being installed.': 'Server sedang dipasang.',
  'The server must be stopped first.': 'Server harus dihentikan dulu.',
  'Only the owner or an admin can delete a server.': 'Hanya pemilik atau admin yang bisa menghapus server.',
  'This node still has servers. Delete them first.': 'Node ini masih punya server. Hapus dulu semuanya.',

  // backups and files
  'A backup is being restored. Wait until that is done.': 'Cadangan sedang dipulihkan. Tunggu sampai selesai.',
  'Stop the server before restoring a backup.': 'Hentikan server sebelum memulihkan cadangan.',
  'A backup of this server is already running.': 'Cadangan server ini sedang dibuat.',
  'Another backup or restore of this server is still running.': 'Pencadangan atau pemulihan lain di server ini masih berjalan.',
  'This backup is locked. Unlock it first.': 'Cadangan ini terkunci. Buka kuncinya dulu.',
  'This backup is still being made.': 'Cadangan ini masih dibuat.',
  'This backup does not exist on the node.': 'Cadangan ini tidak ada di node.',
  'The backup is damaged: its checksum does not match. Nothing was changed.':
    'Cadangannya rusak: checksum tidak cocok. Tidak ada yang diubah.',
  'The node does not know this backup. It was probably restarted before the backup was complete.':
    'Node tidak mengenal cadangan ini. Mungkin node dimulai ulang sebelum cadangan selesai.',
  '%s already exists.': '{1} sudah ada.',
  'The upload was interrupted.': 'Unggahan terputus.',
  'This path is too long.': 'Path ini terlalu panjang.',
  'The archive is damaged: %v.': 'Arsipnya rusak: {1}.',

  // a server whose version nobody knows
  'Nobody knows which version of the game this server has, and a newer one would convert its world for good.':
    'Versi game di server ini tidak diketahui, dan versi yang lebih baru akan mengubah dunianya untuk selamanya.',
  'Say which version it has, or accept the update.': 'Isi versi yang dipakai, atau terima pembaruannya.',
  'Enter a version such as 1.21.11.': 'Isi versi seperti 1.21.11.',
  'The version of this server is known. Change it in its settings.': 'Versi server ini sudah diketahui. Ubah di pengaturannya.',
  'Either say which version it has, or let it be replaced.': 'Pilih salah satu: isi versi yang dipakai, atau biarkan diganti.',

  // add-ons
  'The panel does not know which version of the game this server has, so it cannot tell what fits.':
    'Panel tidak tahu versi game di server ini, jadi tidak bisa menentukan mana yang cocok.',
  'This server came from another panel, and nobody knows which version of the game it has, so the panel cannot tell what fits.':
    'Server ini dipindahkan dari panel lain dan versi gamenya tidak diketahui, jadi panel tidak bisa menentukan mana yang cocok.',
  'Open Reinstall in its settings and enter the version it really has, or choose a version of the add-on yourself.':
    'Buka Pasang ulang di pengaturannya dan isi versi yang sebenarnya, atau pilih sendiri versi add-on-nya.',
  'Write the version it has into its settings, or choose a version of the add-on yourself.':
    'Isi versi yang dipakai di pengaturannya, atau pilih sendiri versi add-on-nya.',
  '%s is already installed.': '{1} sudah terpasang.',
  '%s is already installed from the other source. Remove that one first.':
    '{1} sudah terpasang dari sumber lain. Hapus dulu yang itu.',
  '%s has no version for %s %s on %s.': '{1} belum punya versi untuk {2} {3} di {4}.',
  '%s %s has no .jar file for this server.': '{1} {2} tidak punya berkas .jar untuk server ini.',
  '%s needs more other add-ons than the panel installs at once.':
    '{1} membutuhkan lebih banyak tambahan lain daripada yang dipasang panel sekaligus.',
  'A file named %s is already in the %s folder. Delete or rename it first.':
    'Berkas bernama {1} sudah ada di folder {2}. Hapus atau ganti namanya dulu.',
  'The file of %s is gone. Update or remove it.': 'Berkas {1} hilang. Perbarui atau hapus.',
  'The server is being installed. Wait until that is done.': 'Server sedang dipasang. Tunggu sampai selesai.',

  // databases
  'This server already has a database of this name, or an old one is still being removed.':
    'Server ini sudah punya basis data dengan nama ini, atau yang lama masih dihapus.',
  'This database host is full. Choose another one or ask an admin.':
    'Server basis data ini penuh. Pilih yang lain atau tanya admin.',
  'This panel has no database host yet. An admin can add one.':
    'Panel ini belum punya server basis data. Admin bisa menambahkannya.',

  // moving, sleeping, public page
  'This server has no port that players could connect to.': 'Server ini tidak punya port untuk pemain.',
  'The server does not run, so there is nothing to try.': 'Server tidak berjalan, jadi tidak ada yang bisa dicoba.',
  'The panel is not outside of the network of this node, so its own try would prove nothing.':
    'Panel tidak berada di luar jaringan node ini, jadi percobaannya tidak membuktikan apa-apa.',
  '%s does not lead to the address this node calls from, so the panel cannot tell.':
    '{1} tidak mengarah ke alamat asal node ini, jadi panel tidak bisa memastikannya.',
  'Only an admin can publish a server through a relay.': 'Hanya admin yang bisa membuka server lewat relay.',
  'This is not a relay code. It looks like gpr_…@relay.example.com:8421.': 'Ini bukan kode relay. Bentuknya seperti gpr_…@relay.example.com:8421.',
  'Stop the server before moving it.': 'Hentikan server sebelum memindahkannya.',
  'A backup of this server is running. Wait until it is done.':
    'Pencadangan server ini sedang berjalan. Tunggu sampai selesai.',
  'The server is already on its way to another node.': 'Server sudah dalam perjalanan ke node lain.',
  'The server has arrived on the other node, so it is too late to cancel.':
    'Server sudah sampai di node lain, jadi terlambat untuk membatalkan.',
  'The server is moving to another node. Cancel that first.': 'Server sedang pindah ke node lain. Batalkan itu dulu.',
  'The server is moving to another node. Its ports can be changed when that is done.':
    'Server sedang pindah ke node lain. Portnya bisa diubah setelah selesai.',
  'The server was started meanwhile.': 'Sementara itu server dimulai.',
  'Node %q is too old to move servers. Update it first.':
    'Node {1} terlalu lama untuk memindahkan server. Perbarui dulu.',
  'Must be 0 (never) or between 5 and 1440 minutes.': 'Harus 0 (tidak pernah) atau di antara 5 dan 1440 menit.',
  'Use 3 to 40 lower-case letters, digits and dashes.': 'Pakai 3 sampai 40 huruf kecil, angka, dan tanda hubung.',
  'This address is reserved. Choose another one.': 'Alamat ini dicadangkan. Pilih yang lain.',

  'This server is still getting its world. Wait until that is done.': 'Server ini masih menerima dunianya. Tunggu sampai selesai.',
  'This server is locked, because the panel does not know whether its world arrived. That happens after the panel was restored from a backup. An admin can look at its files and release it.':
    'Server ini terkunci karena panel tidak tahu apakah dunianya sudah sampai. Itu terjadi setelah panel dipulihkan dari cadangan. Admin bisa memeriksa berkasnya lalu melepas kuncinya.',

  // keys and links
  'API keys cannot manage the account. Sign in to the panel for this.':
    'Kunci API tidak bisa mengelola akun. Masuk ke panel untuk ini.',
  'Paste the one line from the .pub file, for example ~/.ssh/id_ed25519.pub.':
    'Tempel satu baris dari berkas .pub, misalnya ~/.ssh/id_ed25519.pub.',
  'You already added this key.': 'Kunci ini sudah kamu tambahkan.',
  'You already have %d SSH keys. Remove one you no longer use.':
    'Kamu sudah punya {1} kunci SSH. Hapus yang tidak lagi dipakai.',
  'This link was already used or has expired. Ask an admin for a new one.':
    'Tautan ini sudah dipakai atau kedaluwarsa. Mintalah yang baru ke admin.',
  'The owner of this server may not have databases. Ask an admin.':
    'Pemilik server ini tidak mendapat jatah basis data. Hubungi admin.',
  'The owner of this server may have %d databases in total, and has them already.':
    'Pemilik server ini boleh punya {1} basis data, dan semuanya sudah terpakai.',
  'Use 1 to 16 lower-case letters, digits and underscores.': 'Pakai 1 sampai 16 huruf kecil, angka, dan garis bawah.',
  'Another server already uses this public address.': 'Alamat publik ini sudah dipakai server lain.',
  'This server has %d backups already. Delete some first.':
    'Server ini sudah punya {1} cadangan. Hapus beberapa dulu.',
  'The server is moving to another node. Back it up when that is done.':
    'Server sedang pindah ke node lain. Buat cadangan setelah selesai.',
  'This server is moving to another node. Wait until it has arrived.':
    'Server ini sedang pindah ke node lain. Tunggu sampai tiba.',
  'This node is too old for the backup storage. Update it first.':
    'Versi node ini terlalu lama untuk penyimpanan cadangan. Perbarui dulu.',
  'No backup storage is set up. An admin can add one under Settings.':
    'Penyimpanan cadangan belum disiapkan. Admin bisa menambahkannya di Pengaturan.',
  'The panel was restarted during the transfer. The server stayed where it was.':
    'Panel dimulai ulang saat server dipindahkan. Server tetap di tempatnya.',
  'The server is on this node already.': 'Server sudah berada di node ini.',
  'The server is not installed, so there is nothing to move. Delete it and create it on the other node.':
    'Server belum terpasang, jadi tidak ada yang dipindahkan. Hapus dan buat lagi di node lain.',
  'Packing the server failed. The node\'s log has details.':
    'Berkas server gagal dikemas. Rinciannya ada di log node.',
  'This node runs version %s and the panel %s. Update the older one.':
    'Node ini memakai versi {1} dan panel {2}. Perbarui yang lebih lama.',
  'The saved keys of the backup storage cannot be read on this panel. An admin has to enter them again.':
    'Kunci penyimpanan cadangan tidak bisa dibaca di panel ini. Admin harus memasukkannya lagi.',
  'Enter the code from your authenticator app.': 'Masukkan kode dari aplikasi autentikator kamu.',
  'Options in front of the key are not supported. Start with the type, such as ssh-ed25519.':
    'Opsi di depan kunci tidak didukung. Mulailah dengan jenisnya, misalnya ssh-ed25519.',
  'You cannot give the %q permission because you do not have it yourself.':
    'Kamu tidak bisa memberi izin {1} karena kamu sendiri tidak memilikinya.',
  'Choose between 1 and 100 events.': 'Pilih 1 sampai 100 peristiwa.',
}
