import type { WorldMessages } from './i18n.svelte'

export const world: WorldMessages = {
  'world.title': 'Mulai dengan dunia yang sudah kamu punya',
  'world.text': 'Dari mode satu pemain, Aternos, atau server Java Edition lama, dikemas sebagai zip. Tanpa itu, game membuat dunia baru.',
  'world.choose': 'Pilih zip',
  'world.choose.other': 'Pilih zip lain',
  'world.help': 'Bagaimana cara mendapat zip-nya?',
  'world.help.single': 'Satu pemain: pilih dunianya, lalu Edit, Make Backup, dan Open Backups Folder.',
  'world.help.aternos': 'Aternos: buka Worlds, pilih dunianya, lalu tekan Download. Dengan Spigot, atau Paper sebelum 26.1, gabungkan dulu Nether dan End ke dalamnya seperti di halaman bantuan mereka.',
  'world.help.server': 'Server lama: kemas folder world, world_nether, dan world_the_end bersama-sama, atau seluruh folder servernya.',
  'world.uploading': 'Mengunggah {name}',
  'world.sent': '{sent} dari {total}',
  'world.looking': 'Memeriksa dunianya',
  'world.cancel': 'Batalkan unggahan',
  'world.too_big': 'Zip ini berukuran {size}. Paling besar {max} yang bisa diunggah.',
  'world.remove': 'Pakai dunia baru saja',

  'world.nameless': 'Dunia tanpa nama',
  'world.version': 'Minecraft {version}',
  'world.played': 'terakhir dimainkan {date}',
  'world.size': '{size} setelah dibuka',
  'world.hardcore': 'hardcore',
  'world.keeps': 'Server juga memakai Minecraft {version}. Versi yang lebih baru akan mengubah dunia ini untuk selamanya; itu masih bisa kamu lakukan nanti, setelah membuat cadangan.',
  'world.settings': 'Tingkat kesulitan dan mode permainan pemain baru mengikuti pengaturan di bawah, bukan dunianya.',

  'world.dimensions': 'Dimensi',
  'world.dimensions.all': 'Overworld, Nether, dan End',
  'world.dimensions.nether': 'Overworld dan Nether. End tidak ada di zip, jadi game membuat yang baru.',
  'world.dimensions.end': 'Overworld dan End. Nether tidak ada di zip, jadi game membuat yang baru.',
  'world.dimensions.only': 'Hanya Overworld. Nether dan End tidak ada di zip, jadi game membuat yang baru.',

  'world.players': 'Pemain',
  'world.players.none': 'Zip ini tidak berisi pemain tersimpan, jadi semua orang mulai tanpa barang mereka.',
  'world.players.keep': { one: '{n} pemain tersimpan mendapatkan lagi inventaris dan posisinya.', other: '{n} pemain tersimpan mendapatkan lagi inventaris dan posisinya.' },
  'world.players.lose.on': {
    one: '{n} pemain tersimpan tidak: dulu bermain tanpa pemeriksaan akun Minecraft, sedangkan server ini memeriksa akun.',
    other: '{n} pemain tersimpan tidak: dulu bermain tanpa pemeriksaan akun Minecraft, sedangkan server ini memeriksa akun.',
  },
  'world.players.lose.off': {
    one: '{n} pemain tersimpan tidak: barangnya terikat pada akun Minecraft, sedangkan server ini tidak memeriksa akun.',
    other: '{n} pemain tersimpan tidak: barangnya terikat pada akun Minecraft, sedangkan server ini tidak memeriksa akun.',
  },
  'world.players.owner': 'Barang orang yang bermain sendiri tersimpan di tempat yang tidak dibaca server. Masukkan dulu ke peti di dalam game lalu kemas lagi dunianya, atau barang itu tertinggal.',

  'world.left': 'Tidak ikut',
  'world.left.text': 'Hanya dunianya yang ikut, tanpa plugin, mod, pengaturan, operator, dan daftar pemain yang diundang.',
  'world.left.found': 'Di zip ini: {names}.',
  'world.left.more': '{names} dan {n} lainnya',

  'world.packs': { one: 'Paket data di dunia ini', other: 'Paket data di dunia ini' },
  'world.packs.accept': 'Aku percaya paket data ini',
  'world.packs.text': 'Paket data ikut dan bisa menjalankan perintah di dalam game begitu server mulai.',
  'world.loader.accept': 'Aku tidak memakai mod yang menambah blok atau barang',
  'world.loader.text': 'Dunia ini pernah dibuka dengan {loader}. Mod yang hanya mengubah tampilan atau kecepatan, seperti Sodium, tidak masalah. Apa pun yang ditambahkan mod lain akan hilang selamanya di server ini. Dunia aslimu tetap seperti semula.',

  'world.vanilla': 'Pakai Vanilla',
  'world.keep': 'Simpan zip milikmu. Gapura menghapus salinannya setelah server menerima dunianya, atau pada {date}.',

  'world.run.title': 'Membawa duniamu',
  'world.run.text': 'Ini tetap berjalan saat kamu meninggalkan halaman. Server baru bisa dimulai setelah semuanya ada.',
  'world.run.checking': 'Memeriksa zip',
  'world.run.installing': 'Memasang Minecraft',
  'world.run.copying': 'Menyalin dunia',
  'world.run.finishing': 'Menyelesaikan',
  'world.run.cancel': 'Batalkan',
  'world.run.failed': 'Duniamu belum berhasil dibawa',
  'world.run.lost': 'Panel tidak menjawab. Halaman ini berlanjut saat panel kembali.',
}
