/** Everybody who plays in the demo. All of them, their addresses and their ids are made up. */
import { hash, shuffled } from './random'

const NAMES = `Wira Tigor nara_ Hendra Laras PakDhe kopi_susu Adit77 Mei Bagas Intan Yoga RizkyOne Joko Putri Oka Dewi Fajar Galih Ratih
Satria Arum Bayu_ Citra Danu Eka Farhan Gita Hafiz Indra Jatmiko Kirana Lintang MbakSri Nanda PakRT Rendy Sinta Teguh Umar Vino Wulan
Yudha Zahra es_teh martabak bakwan kerupuk senja_ hujan_sore nasgor_id warkop24 angkringan anakwarnet begadang_ ronda_malam Ucup Cecep
Asep_ Neng_Ayi Ujang Wayan_ Kadek Komang Made_R Nyoman Ketut21 Boru Ucok Butet_ Daeng Andi_M Rante Lamban pempek rendang77 klepon_
onde2 cendol gorengan sotobetawi tehbotol layangan kelereng congklak gasing petakumpet
sn0wfall zephyr velvet dimsum Nils Marta Tomek Freja Kasper Ines Luca_ Elif Noor Aoife Pavel Sanne Mateo Linh Hana_ Kenji Minh Anouk
Lotte Emre Priya Arjun Zofia Marek Signe Oskar_ Tuva Joao_ Bea Colm Ronan Femke Jonas_ Mirela Dragan Yuna Hiro_ Somchai Nong Ploy
gravelpit mossy_ quietfox bricklayer redpanda47 tuesday_ ironwheat lanternfish pixelmoth oatmilk northbound saltmarsh copperkettle
halfmoon_ paperboat driftwood_ nightbus slowburn foxglove_ tinroof muddyboots birchwood rainyday_ windowseat marblecake
toastcrumb longway longshore plainwater greyheron tallgrass latebus bluekettle softclay stonefruit riverbed_ wintercoat peppercorn
papercrane oldmill smallhours sidestreet teaspoon_ barnowl flintlock_ hedgerow quarry88 sandbar treeline_ undertow wickerman_
switchback thimble_ turnstile underpass wheelbarrow lowtide_ kettlebell inkwell_ hatstand fernhill eastwind drawbridge cobblestone_
bramblebush anthill42 afterglow_ appleseed bootlace campfire_ dovetail earthworm fiddlehead gatepost`.split(/\s+/)

/** Known from the history: she was let in this evening. */
export const NEWCOMER = 'cloudberry'
const free = shuffled(NAMES)
/** So many players that no other server has: nobody is in two places at once. */
export const regulars = (count: number): string[] => free.splice(0, count)

const DOCUMENTATION = ['192.0.2', '198.51.100', '203.0.113'] // RFC 5737: nobody lives there
export const ipOf = (name: string) => `${DOCUMENTATION[hash(name) % 3]}.${(hash(`${name}.`) % 253) + 1}`
export const uuidOf = (name: string) => {
  const hex = [1, 2, 3, 4].map((n) => hash(name + n).toString(16).padStart(8, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-4${hex.slice(13, 16)}-a${hex.slice(17, 20)}-${hex.slice(20)}`
}
/** Steam accounts beyond any that has been handed out. */
const account = (name: string) => 4_000_000_000 + (hash(name) % 90_000_000)
export const steamId = (name: string) => String(76561197960265728n + BigInt(account(name)))
export const steamShort = (name: string) => `[U:1:${account(name)}]`
