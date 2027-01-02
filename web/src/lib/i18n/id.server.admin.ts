/** Like id.server.ts, for what is only said on the administration pages: storage, database servers, imports, webhooks. */
export const server: Record<string, string> = {
  'A region looks like eu-central-1.': 'Region bentuknya seperti eu-central-1.',
  'An address with an IP needs path style.': 'Alamat berupa IP memerlukan bucket di jalur.',
  'An earlier import brought it over already.': 'Impor sebelumnya sudah memindahkannya.',
  'An earlier import left this server here without all of its files. Delete that one first, or there will be two.':
    'Impor sebelumnya meninggalkan server ini di sini tanpa semua berkasnya. Hapus dulu yang itu, atau akan ada dua.',
  'Another database host already has this name.': 'Sudah ada server basis data dengan nama ini.',
  'Backups that the old panel made stay there, as do API keys, SSH keys and two-factor codes of its users.':
    'Cadangan buatan panel lama tetap di sana, begitu juga kunci API, kunci SSH, dan kode dua langkah penggunanya.',
  'Chat not found. Check the chat id; a person must have pressed Start in the bot, a group or channel must have it as a member.':
    'Obrolan tidak ditemukan. Periksa ID-nya; orang harus sudah menekan Start di bot, grup atau kanal harus punya bot itu sebagai anggota.',
  'Choose at least one user or server that is not here yet.':
    'Pilih paling sedikit satu pengguna atau server yang belum ada di sini.',
  'Create a new webhook to switch to or from Telegram.': 'Buat webhook baru untuk beralih ke atau dari Telegram.',
  'Enter a host name or IP address without a port, or leave it empty.':
    'Isi nama host atau alamat IP tanpa port, atau kosongkan.',
  'Enter a host name or IP address without a port.': 'Isi nama host atau alamat IP tanpa port.',
  'Enter an address like https://s3.example.com.': 'Isi alamat seperti https://s3.example.com.',
  'Enter an application API key of the old panel.': 'Isi kunci API aplikasi dari panel lama.',
  'Enter only the address of the service; the bucket goes in its own field.':
    'Isi alamat layanannya saja; bucket punya isian sendiri.',
  'Enter the access key.': 'Isi kunci aksesnya.',
  'Enter the address of the old panel, like https://panel.example.com.':
    'Isi alamat panel lama, seperti https://panel.example.com.',
  'Enter the name of an account that may create databases and users.':
    'Isi nama akun yang boleh membuat basis data dan pengguna.',
  'Enter the name of the bucket.': 'Isi nama bucketnya.',
  'Enter the password again, because the address or the username changed.':
    'Isi lagi kata sandinya, karena alamat atau nama penggunanya berubah.',
  'Enter the password of this account.': 'Isi kata sandi akun ini.',
  'Enter the secret key.': 'Isi kunci rahasianya.',
  'Enter the token you got from @BotFather.': 'Isi token yang kamu dapat dari @BotFather.',
  'Everybody becomes an ordinary user here, also the administrators of the old panel.':
    'Semua orang menjadi pengguna biasa di sini, termasuk administrator panel lama.',
  'Files can only be brought over with a client key. Make a new plan with one.':
    'Berkas hanya bisa dipindahkan dengan kunci klien. Mulai impor baru dengan kunci itu.',
  'It has its own start command there, which cannot be converted. Compare the start command here before you start it.':
    'Server ini punya perintah mulai sendiri di sana yang tidak bisa diubah. Bandingkan perintah mulainya di sini sebelum menyalakannya.',
  'It has no memory limit there. Here every server has one; it gets %d MB, which you can change.':
    'Di sana memorinya tanpa batas. Di sini tiap server punya batas; ia mendapat {1} MB, dan bisa kamu ubah.',
  'It has Minecraft %s, as its own files say. That is in its settings now instead of %q, so reinstalling it does not change the version.':
    'Versinya Minecraft {1}, menurut berkasnya sendiri. Sekarang itu yang tercatat di pengaturannya, bukan {2}, jadi pasang ulang tidak mengubah versinya.',
  'Nobody can tell from its files which version of Minecraft it has. Fill it in when you reinstall the server; until then nothing newer is fetched without asking you.':
    'Versi Minecraft-nya tidak bisa dikenali dari berkasnya. Isi versinya saat kamu memasang ulang server ini; sebelum itu, tidak ada versi lain yang diunduh tanpa bertanya dulu.',
  'Nobody knows which version its world needs: its settings name none, and the program of this template is not among its files.':
    'Versi yang dibutuhkan dunianya tidak diketahui: pengaturannya tidak menyebut versi, dan program untuk templat ini tidak ada di antara berkasnya.',
  'The newest version would convert the world for good.': 'Versi terbaru akan mengubah dunianya untuk selamanya.',
  'Set the real version on the old panel and make a new plan.': 'Isi versi yang sebenarnya di panel lama, lalu mulai impor baru.',
  '%s did not come along, or not as it is there.': '{1} tidak ikut pindah, atau isinya berbeda dengan yang di sana.',
  'Without it the server would need a new one, and a newer version converts its world for good.':
    'Tanpa itu server perlu yang baru, dan versi yang lebih baru mengubah dunianya untuk selamanya.',
  'An earlier try may have brought some of the files of this server already. Run it again with its files, or delete the server here first.':
    'Percobaan sebelumnya mungkin sudah membawa sebagian berkas server ini. Jalankan lagi beserta berkasnya, atau hapus dulu server ini di sini.',
  'Look at the file on the old panel and run it again.': 'Periksa berkas itu di panel lama, lalu jalankan lagi.',
  'It is running there. Files may change while they are packed, so stop it first for a clean copy.':
    'Server sedang berjalan di sana. Berkas bisa berubah saat dikemas, jadi hentikan dulu agar salinannya bersih.',
  'It is suspended there and will be suspended here.': 'Ditangguhkan di sana dan akan ditangguhkan di sini.',
  'Its files come along, so nothing has to be installed. Reinstalling it here may fail: the egg\'s install script expects Docker.':
    'Berkasnya ikut pindah, jadi tidak perlu dipasang. Pasang ulang di sini bisa gagal: skrip pemasangan egg-nya mengharapkan Docker.',
  'Its installation on the old panel is not complete.': 'Pemasangannya di panel lama belum selesai.',
  'Its node on the old panel does not answer. Files can only be brought over while it is on.':
    'Node-nya di panel lama tidak menjawab. Berkas hanya bisa dipindahkan selama node itu menyala.',
  'Its owner %q was not brought over, so the server belongs to %s.':
    'Pemiliknya {1} tidak ikut dipindahkan, jadi server ini milik {2}.',
  'Leave out the name and password in the address.': 'Buang nama dan kata sandi dari alamatnya.',
  'Must be a number, negative for groups, or the @name of a public channel.':
    'Harus berupa angka, negatif untuk grup, atau @nama kanal publik.',
  'New servers are not started. Stop a server on the old panel before you start it here, so that nobody plays on both.':
    'Server baru tidak dinyalakan. Hentikan server di panel lama sebelum menyalakannya di sini, supaya tidak ada yang bermain di keduanya.',
  'Nobody accepted the Minecraft EULA on the old server as far as can be seen. The server does not start here until its owner accepts it in the settings.':
    'Sejauh yang terlihat, EULA Minecraft belum disetujui di server lama. Server tidak bisa mulai di sini sampai pemiliknya menyetujuinya di pengaturan.',
  'Passwords cannot be taken over. New accounts get none that works; afterwards, hand out a password link for each under Users.':
    'Kata sandi tidak bisa dipindahkan. Akun baru belum punya kata sandi yang berlaku; sesudahnya, bagikan tautan kata sandi untuk masing-masing.',
  'Players need the new address of each server, unless you point its old name to this machine.':
    'Pemain perlu alamat baru tiap server, kecuali kamu mengarahkan nama lamanya ke mesin ini.',
  'Servers still have databases on this host. Delete those first.':
    'Masih ada server yang punya basis data di sini. Hapus dulu semuanya.',
  'Telegram does not know this bot token. Copy it again from @BotFather.':
    'Telegram tidak mengenal token bot ini. Salin lagi dari @BotFather.',
  'The application key may not read %s. Give it read permission for everything and try again.':
    'Kunci aplikasi tidak boleh membaca {1}. Beri izin baca untuk semuanya, lalu coba lagi.',
  'The application key may not read allocations. Give it read permission for everything and try again.':
    'Kunci aplikasi tidak boleh membaca allocations. Beri izin baca untuk semuanya, lalu coba lagi.',
  'The backup storage could not be reached. Check the address; the panel\'s log has details.':
    'Penyimpanan cadangan tidak terjangkau. Periksa alamatnya; rinciannya ada di log panel.',
  'The backup storage denied access. The key needs to read, write and delete objects in this bucket.':
    'Penyimpanan cadangan menolak akses. Kuncinya harus boleh membaca, menulis, dan menghapus objek di bucket ini.',
  'The backup storage did not answer in time.': 'Penyimpanan cadangan tidak menjawab tepat waktu.',
  'The backup storage does not know this access key.': 'Penyimpanan cadangan tidak mengenal kunci akses ini.',
  'The backup storage refused the signature. Check the secret key and the region.':
    'Penyimpanan cadangan menolak tanda tangannya. Periksa kunci rahasia dan regionnya.',
  'The backups in the present bucket (%d) were not found in the new one. Delete them first, or copy the bucket\'s content over.':
    'Cadangan di bucket yang sekarang ({1}) tidak ditemukan di bucket baru. Hapus dulu, atau salin isi bucketnya.',
  'The bot is not in this group or channel. Add it and try again.':
    'Bot belum ada di grup atau kanal ini. Tambahkan, lalu coba lagi.',
  'The bot may not write first. Open it in Telegram and press Start.':
    'Bot tidak boleh menulis lebih dulu. Buka botnya di Telegram dan tekan Start.',
  'The bot may not write in this chat. Give it the right to send messages.':
    'Bot tidak boleh menulis di obrolan ini. Beri hak untuk mengirim pesan.',
  'The bot was blocked by this person.': 'Bot diblokir oleh orang ini.',
  'The client key belongs to %s, who is not an administrator of the old panel. Create it as an administrator.':
    'Kunci klien ini milik {1}, yang bukan administrator panel lama. Buatlah sebagai administrator.',
  'The clock of the panel\'s machine is wrong, so the backup storage refuses its requests.':
    'Jam mesin panel salah, jadi penyimpanan cadangan menolak permintaannya.',
  'The host already has a database or user of this name.':
    'Server ini sudah punya basis data atau pengguna dengan nama itu.',
  'The host refused the username and password.': 'Server menolak nama pengguna dan kata sandinya.',
  'The import was cancelled.': 'Impor dibatalkan.',
  'The server exists here without all of its files and stays suspended.': 'Server ada di sini tanpa semua berkasnya dan tetap ditangguhkan.',
  'The keys of this import cannot be read any more. Make a new plan.':
    'Kunci impor ini tidak bisa dibaca lagi. Mulai impor baru.',
  'The old panel answered %s.': 'Panel lama menjawab {1}.',
  'The old panel does not accept the %s key. Create a new one there and try again.':
    'Panel lama tidak menerima kunci {1}. Buat yang baru di sana, lalu coba lagi.',
  'The old panel does not allow this with the client key.': 'Panel lama tidak mengizinkan ini dengan kunci klien.',
  'The old panel is only read. The one exception: for each server whose files you bring over, a temporary archive is made there, downloaded and deleted again.':
    'Panel lama hanya dibaca. Satu pengecualian: untuk tiap server yang berkasnya kamu pindahkan, sebuah arsip sementara dibuat di sana, diunduh, lalu dihapus lagi.',
  'The old panel is reached without encryption, so its keys can be read on the way. Delete them there when you are done.':
    'Panel lama dijangkau tanpa enkripsi, jadi kuncinya bisa terbaca di jalan. Hapus kunci itu di sana setelah selesai.',
  'The old panel is restoring a backup of it. Wait until that is done.':
    'Panel lama sedang memulihkan cadangannya. Tunggu sampai selesai.',
  'The old panel keeps asking to slow down. Try again in a few minutes.':
    'Panel lama terus meminta agar pelan-pelan. Coba lagi beberapa menit lagi.',
  'The old server has no room for the temporary archive. Raise its disk limit there, or delete files it does not need, and try again.':
    'Server lama tidak punya ruang untuk arsip sementara. Naikkan batas disknya di sana atau hapus berkas yang tidak perlu, lalu coba lagi.',
  'The panel was restarted while this import was running. What was done is kept; run the rest again.':
    'Panel dimulai ulang saat impor ini berjalan. Yang sudah selesai tetap ada; jalankan lagi sisanya.',
  'The panel was restarted while this server was brought over. Run it again.':
    'Panel dimulai ulang saat server ini dipindahkan. Jalankan lagi.',
  'The region or the address of the backup storage is wrong.': 'Region atau alamat penyimpanan cadangan salah.',
  'The server does not start here until its owner agrees to %q in the settings.':
    'Server tidak bisa mulai di sini sampai pemiliknya menyetujui {1} di pengaturan.',
  'The server uses Java %s there, which this template does not offer. Check the Java version before you start it.':
    'Server ini memakai Java {1} di sana, yang tidak ditawarkan templat ini. Periksa versi Java sebelum menyalakannya.',
  'The setting %q does not fit the template and was set to its default.':
    'Pengaturan {1} tidak cocok dengan templatnya dan memakai nilai bawaan.',
  'The setting %q is empty and needs a value before the server can start.':
    'Pengaturan {1} kosong dan perlu diisi sebelum server bisa mulai.',
  'The template knows no use for these additional ports: %s. Plugins that need them must be set up with other ones.':
    'Templatnya tidak memakai port tambahan ini: {1}. Plugin yang memerlukannya harus diatur dengan port lain.',
  'The temporary archive %s could not be deleted on the old panel. Delete it there.':
    'Arsip sementara {1} gagal dihapus di panel lama. Hapus di sana.',
  'There are still backups in this storage (%d), of %s and other servers. Delete them first.':
    'Masih ada cadangan di penyimpanan ini ({1}), milik {2} dan server lain. Hapus dulu.',
  'There are still backups in this storage (%d), of %s. Delete them first.':
    'Masih ada cadangan di penyimpanan ini ({1}), milik {2}. Hapus dulu.',
  'This bucket does not exist in the backup storage.': 'Bucket ini tidak ada di penyimpanan cadangan.',
  'This does not look like a bot token. It has the form 123456:ABC-DEF…':
    'Ini tidak seperti token bot. Bentuknya 123456:ABC-DEF…',
  'This import is over and its keys are forgotten. Make a new plan to bring over more.':
    'Impor ini sudah selesai dan kuncinya dilupakan. Mulai impor baru untuk memindahkan yang lain.',
  'This import is running already.': 'Impor ini sudah berjalan.',
  'This is a client key. The application key is made in the admin area of the old panel, Application API.':
    'Ini kunci klien. Kunci aplikasi dibuat di area admin panel lama, Application API.',
  'This is an application key. The client key is made under your account in the old panel, API Credentials.':
    'Ini kunci aplikasi. Kunci klien dibuat di akunmu di panel lama, API Credentials.',
  'This is not an API key.': 'Ini bukan kunci API.',
  'This key may not read allocations.': 'Kunci ini tidak boleh membaca allocations.',
  'Use letters, digits, spaces and . _ - / only.': 'Pakai huruf, angka, spasi, dan . _ - / saja.',
  'Without a client key no files can be brought over, and it is not known which servers are running.':
    'Tanpa kunci klien, berkas tidak bisa dipindahkan, dan tidak diketahui server mana yang sedang berjalan.',
  'The old panel hands out no files of a suspended server. Lift the suspension there and run it again; it will still be suspended here.':
    'Panel lama tidak memberikan berkas server yang ditangguhkan. Lepas penangguhannya di sana lalu coba lagi; di sini server tetap ditangguhkan.',
  'Its files are larger than its disk limit of %d MB, even packed.':
    'Berkasnya melebihi batas disk {1} MB, bahkan setelah dikemas.',
  'Its egg cannot be converted (%s). Choose a template for it.':
    'Egg-nya tidak bisa dikonversi ({1}). Pilih templat untuknya.',
  'It kept its %s port %d, which is outside the range of the node, %d to %d. Make sure the firewall there lets it in.':
    'Port {1} tetap {2}, di luar rentang node-nya, {3} sampai {4}. Pastikan firewall di sana mengizinkannya.',
  'Its %s port %d is taken on the new node, so it got another one.':
    'Port {1} {2} sudah dipakai di node baru, jadi server mendapat port lain.',
  'The new server was deleted meanwhile.': 'Server barunya terhapus sementara itu.',
  'The node of the new server is not connected.': 'Node server barunya tidak tersambung.',
  'The chosen template does not exist any more.': 'Templat yang dipilih sudah tidak ada.',
  'An earlier try made this server here with another template. Delete it first.':
    'Percobaan sebelumnya sudah membuat server ini dengan templat lain. Hapus dulu yang itu.',
  'This import was changed meanwhile. Look at it again.': 'Impor ini berubah sementara itu. Periksa lagi.',
  'The old panel needed more than two hours to pack the files.':
    'Panel lama butuh lebih dari dua jam untuk mengemas berkasnya.',
  'The old panel gave an answer that this version cannot read.':
    'Panel lama memberi jawaban yang tidak bisa dibaca versi ini.',
  'The host refused to %s (error %d).': 'Server basis data menolak: {1} (galat {2}).',
  'This account may not %s. Give it all privileges on *.* with the grant option.':
    'Akun ini tidak boleh: {1}. Beri semua hak atas *.* beserta opsi grant.',
  'This Telegram account no longer exists.': 'Akun Telegram ini sudah tidak ada.',
  'This group no longer exists.': 'Grup ini sudah tidak ada.',
  'The local node is part of the panel. Start the panel with --no-local-node to do without it.':
    'Node lokal bagian dari panel. Jalankan panel dengan --no-local-node bila tidak membutuhkannya.',
  '%s could not be brought over. The others are fine. The reasons are below; run those again when they are solved.':
    'Ada yang belum berhasil dipindahkan. Sisanya aman. Alasannya ada di bawah; ulangi setelah diatasi.',
  '%s did not hand out the archive (%s).': 'Node lama tidak memberikan arsipnya ({2}).',
  'A port for the relay is a number from 1024 to 65535.': 'Port untuk relay adalah angka dari 1024 sampai 65535.',
  'Use at most %d ports.': 'Paling banyak {1} port.',
  'A server on this machine already uses %d. Choose other ports.': 'Server di mesin ini sudah memakai {1}. Pilih port lain.',
  'The node on this machine uses %d to %d for its own servers. Choose other ports.':
    'Node di mesin ini memakai {1} sampai {2} untuk server-nya sendiri. Pilih port lain.',
}
