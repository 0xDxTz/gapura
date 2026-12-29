/** Conversations. Capital letters are the people in them; each line is said by one. */
import { int, shuffled } from './random'
import type { Beat, Cast } from './voice'

export const MINECRAFT = `
A: ada yang jual mending?|B: aku ada dua, 12 diamond satunya|A: oke, ketemu di pasar ya|B: otw
A: is the nether hub still being worked on|B: north tunnel is done, west is about halfway|A: nice, i can bring more packed ice tonight
A: siapa yang nutup jembatan utara?|B: aku, creeper kemarin. bentar lagi selesai|A: oh oke, makasih ya
A: anyone selling quartz?|B: check the shop next to spawn, 2 stacks for 5 diamonds|A: perfect
A: peternakan dombanya udah jalan|B: wih, semua warna?|A: 16 warna, ambil aja di gudang
A: morning all|B: pagi!|C: hey
A: does anyone have a spare elytra i can borrow|B: ender chest at the hub, second row. put it back after :)|A: legend
A: besok jadi lawan wither?|B: jadi, jam 8 malam|C: ikut|A: bawa bow sama golden apple
A: map wall is almost finished, just the south edge left|B: need anything?|A: light blue concrete if you have some
A: brb makan dulu
A: lag nggak sih?|B: aman di sini|A: berarti wifi rumah
A: found a mushroom island at about 4000 -2100|B: finally|C: jangan dibangun dulu, buat farm aja|A: agreed
A: ada yang liat kucingku? namanya Mochi|B: di atap balai desa, dari tadi duduk di situ|A: hahaha oke makasih
A: villager hall rules: put the lids back please|B: that was me, sorry|A: no worries
A: butuh bantuan angkat shulker, base baru jauh banget|B: tp aku
A: who left a full set of netherite armor in the lost and found|B: ITU PUNYAKU|A: haha come get it
A: kolam depan rumahmu bagus|B: makasih, masih kurang lampion
A: the clock tower chimes now|B: wait how|A: note blocks and way too much redstone
A: tukar 3 stack oak log sama spruce dong|B: boleh, di peti depan rumahku
A: pasar buka lagi?|B: buka, ada roket sama wortel emas
A: i keep dying to the same creeper|B: at least its loyal
A: jangan lupa voting tema build minggu ini|B: apa aja pilihannya?|A: pelabuhan, stasiun, sama candi|B: candi dong
A: gn everyone|B: night!
A: is the iron farm public?|B: yes, just leave a few golems alone|A: they are safe with me
A: ada yang punya bibit torchflower?|B: aku simpan 4, ambil di peti nomor 12|A: siap, nanti aku ganti wortel emas
A: road from spawn to the harbour is paved now|B: walked it today, looks great
A: jam berapa event mancing?|B: habis isya, di dermaga|C: hadiahnya apa|B: trident
A: my horse is stuck on the roof of the library|B: how|A: i would also like to know
A: tolong jangan tebang pohon di taman ya|B: siap, tadi aku tanam ulang dua
A: how far out is the new end city run|B: about 6k blocks, bring rockets|A: i have two stacks
A: gudang bersama sudah aku rapikan|B: wih, mantap|C: akhirnya ketemu redstone-ku
A: looking for someone to swap mangrove for cherry|B: i have too much cherry, come by
A: kereta ke pelabuhan berhenti di tengah|B: rel nomor 40-an kurang power, aku benerin
A: does the bakery count as a shop|B: if it sells bread|A: it sells bread
A: rumahku kebanyakan jendela nggak?|B: nggak, malah kurang|A: oke tambah lagi
A: beacon at the quarry is on haste two now|B: that explains the hole
A: ada yang nemu ancient city?|B: ada, bawah gunung es. hati hati|A: bawa wol yang banyak
A: museum opens saturday, i still need a dragon head|B: i can lend you mine
A: pinjem fortune 3 sebentar boleh?|B: boleh, di meja kerjaku
A: whoever feeds my cats, thank you|B: they looked at me until i did
A: papan nama di balai desa salah ketik|B: baru sadar, aku ganti
A: trading post restocked: glass, terracotta, honey|B: all colours?|A: all but brown
A: peta desa sudah sampai barat sungai|B: keren, timur biar aku
A: need two people for the drain at the ocean monument|B: me|C: me too, 5 min
A: tadi mati di tambang, barang masih aman?|B: aku ambilin, taruh di shulker biru|A: penyelamat`

export const MODDED = `
A: the big wheel finally has enough stress|B: how many water wheels|A: nine. do not ask
A: sabuk konveyornya kebalik|B: hehe iya, bentar
A: train line two reaches the quarry now|B: does it stop there|A: it does since an hour ago
A: gudang otomatis sudah nyala, tinggal lempar barang ke corong|B: ajaib
A: is anyone using the crusher|B: done in a minute|A: no rush
A: view distance jauh banget sekarang, gunung kelihatan dari spawn|B: iya sejak semalam
A: mixer needs more heat|B: blaze burner is in the chest on the left
A: siapa yang bikin jembatan gantung?|B: aku, pakai pulley|A: keren banget
A: the clock on the station is ten minutes late|B: so is the train
A: butuh andesit 5 stack|B: ada di gudang lantai dua
A: contraption ate my boat|B: it does that, stand further back
A: besok kita sambung listrik ke kampung sebelah?|B: gas`

export const CREATIVE = `
A: is plot 14 free|B: claimed yesterday, 15 is free
A: boleh pinjam desain atap joglo-mu?|B: boleh, copy aja dari plot 7
A: how did you do the curved stairs|B: slabs and a lot of patience
A: finished the harbour, feedback welcome|B: the crane is so good|A: thanks, took me all week
A: warna temboknya terlalu terang nggak?|B: coba campur calcite sama diorite
A: contest theme is lighthouses, ends sunday|B: on it
A: patungnya miring?|B: sengaja|A: oh pantes
A: anyone have a nice dark palette|B: deepslate, spruce and a bit of copper`

export const RUST = `
A: anyone near dome|B: no
A: selling 4k sulfur at outpost vending|B: how much scrap|A: 500|B: omw
A: heli di atas launch site|B: gas, 3 orang|A: masih ada yg punya hv?
A: cargo jam berapa?|B: baru spawn barusan
A: nice base at G14|B: thanks, please leave it standing
A: when is the next wipe|B: thursday, map only
A: ada tim yang masih buka slot?|B: kita kurang satu, dc di deskripsi
A: who took my horse|B: which one|A: the brown one|B: they are all brown
A: gg
A: malam banget ini server masih rame|B: weekend
A: trading rockets for pipes|B: how many|A: 10 for 3
A: train yard clear?|B: no lol
A: lost my way in the snow|B: follow the road to outpost
A: jual pintu besi 3, murah|B: di mana|A: vending sebelah bandit camp
A: who needs a ride to oil rig|B: me|C: two of us
A: bradley sudah turun|B: aku ambil kiri
A: is the bridge at K9 yours|B: public, just close the gate
A: butuh tech trash 10|B: tukar sama 200 lowgrade?|A: deal
A: server jalan mulus malam ini|B: iya, 130an fps
A: minicopter for sale, low mileage|B: how low|A: it has seen things`

export const FACTORIO = `
A: main bus is out of copper again|B: second patch is connected in 5 min
A: jangan lewat rel barat, lagi aku sambung|B: oke
A: launching rocket 14|B: nice, white science is saturated now
A: siapa yang matiin nuklir|B: ganti fuel cell, sebentar
A: biters at the north wall|B: turrets are fine, they just need ammo belts
A: 60 spm stable|B: finally
A: kereta minyak nyangkut di persimpangan|B: sinyalnya kurang satu, sudah aku pasang
A: need more steel before we expand|B: two more furnace columns going up now
A: roket berikutnya isi satelit ya|B: siap
A: who built the 4-lane balancer|B: blueprint book, page 2|A: bless you
A: lampu di utara mati semua|B: brownout, solar lagi ditambah
A: can i remove the old smelter|B: wait, purple science still uses it|A: ok ok`

export const TERRARIA = `
A: plantera sekarang?|B: tunggu, arena belum selesai
A: got the terra blade :)|B: jealous
A: peti ikan di dekat danau|B: makasih
A: blood moon, balik ke rumah
A: i need 20 more chlorophyte|B: under the jungle, left side
A: npc guide pindah rumah lagi|B: biarin, dia betah di gudang
A: fishing quest is done, got the crate|B: anything good|A: a very small hat
A: siapa mau ikut ke dungeon?|B: aku, bentar beli potion
A: made a skybridge all the way to the ocean|B: thats why i keep hitting my head
A: boss jam 9 ya|B: oke
A: world is 43 percent hallow now|B: dig the trench wider`

/** A handful of lines with the time people need to type them. Nothing is repeated before all was said. */
export function talk(c: Cast, book: string, say: (who: string, text: string) => string): Beat[] {
  c.memo.book ??= []
  // Long enough for nobody to notice, and then again from the start.
  if (!c.memo.book.length) c.memo.book = shuffled(book.trim().split('\n'))
  const people = shuffled(c.players)
  const at = c.memo.book.findIndex((t: string) => 'ABC'.split('').filter((r) => t.includes(`${r}: `)).length <= people.length)
  if (at < 0) return []
  const [thread] = c.memo.book.splice(at, 1) as [string]
  return thread.split('|').map((line, i): Beat => [i ? int(3, 6) + line.length / 9 : 0, say(people['ABC'.indexOf(line[0]!)]!, line.slice(3))])
}
