/** The few words of the public page, apart from the app's so that it stays small. */
const en = {
  online: 'Online',
  offline: 'Offline',
  starting: 'Starting',
  sleeping: 'Asleep',
  'sleeping.text': 'Nobody is playing. Join and it wakes up; the first try may need a minute.',
  'starting.text': 'It will be ready in a moment.',
  'offline.text': 'It is not running right now.',
  players: { one: '{n} of {max} player online', other: '{n} of {max} players online' },
  empty: 'Nobody is online. Be the first.',
  address: 'Address',
  copy: 'Copy',
  copied: 'Copied',
  updated: 'Updated {when}',
  lost: 'No answer at the moment. This is how it was {when}.',
  missing: 'There is no server here',
  'missing.text': 'The address may be mistyped, or the owner has taken this page down.',
  failed: 'The panel does not answer',
  'failed.text': 'This page tries again by itself.',
  loading: 'Loading',
  by: 'Runs on',
}
type Texts = typeof en

const id: Texts = {
  online: 'Online',
  offline: 'Mati',
  starting: 'Sedang memulai',
  sleeping: 'Tidur',
  'sleeping.text': 'Tidak ada yang bermain. Masuk saja dan server akan bangun; percobaan pertama mungkin perlu semenit.',
  'starting.text': 'Sebentar lagi siap.',
  'offline.text': 'Server sedang tidak berjalan.',
  players: { one: '{n} dari {max} pemain online', other: '{n} dari {max} pemain online' },
  empty: 'Belum ada yang bermain. Jadilah yang pertama.',
  address: 'Alamat',
  copy: 'Salin',
  copied: 'Tersalin',
  updated: 'Diperbarui {when}',
  lost: 'Sedang tidak ada jawaban. Ini keadaannya {when}.',
  missing: 'Tidak ada server di sini',
  'missing.text': 'Mungkin alamatnya salah ketik, atau pemiliknya menutup halaman ini.',
  failed: 'Panel tidak menjawab',
  'failed.text': 'Halaman ini mencoba lagi sendiri.',
  loading: 'Memuat',
  by: 'Berjalan di',
}

export const texts = { en, id }
export type Locale = keyof typeof texts
export type Word = { [K in keyof Texts]: Texts[K] extends string ? K : never }[keyof Texts]

export function fill(text: string, vars: Record<string, string>): string {
  return text.replace(/\{(\w+)\}/g, (_, name: string) => vars[name] ?? '')
}
