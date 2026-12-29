/** What happened before the visitor came: schedules that ran, the backups they made, and who did what. */
import type { Activity, Backup, Member, Schedule } from '$lib/api'
import { load } from '$lib/storage'
import { parse, upcoming } from '../pages/server/schedules/cron'
import { users, type MockServer } from './data'
import { ipOf, NEWCOMER } from './people'
import { ago, between, hash, int, newId, pick } from './random'

const NOW = Date.now()
/** What people here have typed is in the language the demo begins in, and stays so. */
const typed = (en: string, id: string) => (load<string>('locale', navigator.language).startsWith('id') ? id : en)
const minutesAgo = (at: Date | string) => (NOW - new Date(at).getTime()) / 60_000
/** The times a schedule should have run in the last days, newest first. */
const ran = (cron: string, zone: string, days: number): Date[] => {
  const from = new Date(NOW - days * 864e5)
  return upcoming(parse(cron)!, zone, days * 24 + 1, from).filter((d) => d.getTime() < NOW - 300_000).reverse()
}

// ---------- activity ----------

let sequence = 1000
export const record = (event: string, actor: string, minutes: number, server?: MockServer, data?: Record<string, unknown>): Activity => ({
  id: String(++sequence), event, actor_id: users.find((u) => u.username === actor)?.id, actor_name: actor,
  server_id: server?.detail.id, server_name: server?.detail.name, ip: users.some((u) => u.username === actor) ? ipOf(actor) : undefined, data, at: ago(minutes),
})
/** Newest first. */
export const activity: Activity[] = []
const remember = (...entries: Activity[]) => {
  activity.push(...entries)
  activity.sort((a, b) => (a.at < b.at ? 1 : -1))
}

// ---------- schedules and backups ----------

const JAKARTA = 'Asia/Jakarta'
const schedule = (name: string, cron: string, steps: Schedule['steps'], more: Partial<Schedule> = {}): Schedule => {
  const enabled = more.enabled ?? true
  return { id: newId(), name, cron, timezone: JAKARTA, enabled, only_online: false, steps, next_run_at: enabled ? upcoming(parse(cron)!, JAKARTA, 1)[0]?.toISOString() : undefined, last_run_at: ran(cron, JAKARTA, 30)[0]?.toISOString(), last_result: 'ok', ...more }
}
const say = (payload: string, delay_seconds = 0) => ({ action: 'command', payload, delay_seconds })

export function makeSchedules({ detail }: MockServer): Schedule[] {
  switch (detail.id) {
    case 'survival':
      return [
        schedule(typed('Nightly backup', 'Cadangan malam'), '0 4 * * *', [say(typed('say Backup in one minute', 'say Cadangan mulai satu menit lagi')), { action: 'backup', payload: '7', delay_seconds: 60 }]),
        schedule(typed('Weekly restart', 'Mulai ulang mingguan'), '30 5 * * 1', [say(typed('say Restart in five minutes', 'say Server mulai ulang lima menit lagi')), say(typed('say Restart in one minute', 'say Server mulai ulang satu menit lagi'), 240), { action: 'power', payload: 'restart', delay_seconds: 60 }], { enabled: false, last_run_at: ran('30 5 * * 1', JAKARTA, 21)[1]?.toISOString() }),
        schedule(typed('Friday build night', 'Malam membangun'), '0 19 * * 5', [say(typed('say Build night starts now', 'say Malam membangun dimulai'))], { only_online: true }),
      ]
    case 'kampung':
    case 'sekar-smp':
      return [schedule(typed('Nightly backup', 'Cadangan malam'), '30 4 * * *', [{ action: 'backup', payload: '5', delay_seconds: 0 }])]
    case 'rust-main':
      return [schedule(typed('Backup before the wipe', 'Cadangan sebelum wipe'), '0 9 * * 4', [say(typed('say The map is saved now. Wipe at 10:00', 'say Peta disimpan sekarang. Wipe pukul 10:00')), { action: 'backup', payload: '4', delay_seconds: 0 }])]
    case 'midgard-3':
    case 'megabase':
      return [schedule(typed('Nightly backup', 'Cadangan malam'), '15 4 * * *', [{ action: 'backup', payload: '7', delay_seconds: 0 }])]
    default:
      return []
  }
}

const sha = (id: string) => Array.from({ length: 8 }, (_, i) => hash(id + i).toString(16).padStart(8, '0')).join('')

export function makeBackups(s: MockServer, schedules: Schedule[]): Backup[] {
  const packed = s.disk * 1024 * 1024 * 0.43
  const at = (name: string, minutes: number, by: string, more: Partial<Backup> = {}): Backup => {
    const id = newId()
    // A world only grows, a little every day.
    const size_bytes = Math.round(packed * (1 - minutes / 1440 / 260) * between(0.998, 1.002))
    return { id, name, state: 'ready', size_bytes, sha256: sha(id), location: 'node', locked: false, created_by: by, created_at: ago(minutes), completed_at: ago(minutes - Math.max(0.4, size_bytes / 9e9)), ...more }
  }
  const list: Backup[] = []
  for (const plan of schedules) {
    const step = plan.steps.find((x) => x.action === 'backup')
    const wait = plan.steps.reduce((n, x) => n + x.delay_seconds, 0) / 60
    if (step) for (const run of ran(plan.cron, plan.timezone, 30).slice(0, Number(step.payload))) list.push(at(plan.name, minutesAgo(run) - wait, `schedule: ${plan.name}`))
  }
  if (s.detail.id === 'survival') {
    list.push(at(typed('Before the LuckPerms update', 'Sebelum LuckPerms diperbarui'), 2 * 1440 + 312, 'raka', { locked: true, location: 's3' }), at(typed('End of season one', 'Akhir musim pertama'), 26 * 1440 + 95, 'raka', { locked: true, location: 's3' }))
  }
  if (s.detail.id === 'palpagos') list.push(at(typed('Before the crash hunt', 'Sebelum cari sebab crash'), 1440 + 40, 'raka'))
  return list.sort((a, b) => (a.created_at < b.created_at ? 1 : -1))
}

/** Tells the log what the schedules and backups of a server show. */
export function tell(s: MockServer, schedules: Schedule[], backups: Backup[]) {
  for (const plan of schedules) {
    if (!plan.enabled) continue
    remember(...ran(plan.cron, plan.timezone, 9).map((run) => record('schedule.run', `schedule: ${plan.name}`, minutesAgo(run) - plan.steps.reduce((n, x) => n + x.delay_seconds, 0) / 60, s, { schedule_id: plan.id, name: plan.name, result: 'ok' })))
  }
  for (const b of backups) {
    if (minutesAgo(b.created_at) > 9 * 1440) continue
    remember(record('backup.done', 'system', minutesAgo(b.completed_at!), s, { backup_id: b.id, name: b.name, size_bytes: b.size_bytes }))
    if (!b.created_by.startsWith('schedule')) remember(record('backup.create', b.created_by, minutesAgo(b.created_at), s, { backup_id: b.id, name: b.name, location: b.location }))
  }
}

// ---------- people ----------

const MODERATOR = ['console.read', 'console.write', 'power', 'files.read', 'backups.read', 'schedules.read', 'activity.read']
export const makeMembers = (id: string): Member[] => {
  const member = (user_id: string, permissions: string[], days: number): Member => {
    const u = users.find((x) => x.id === user_id)!
    return { user_id, username: u.username, email: u.email, permissions, created_at: ago(days * 1440) }
  }
  if (id === 'survival') return [member('u-sekar', MODERATOR, 58), member('u-mila', ['console.read', 'files.read', 'files.write', 'backups.read', 'backups.write', 'activity.read'], 21), member('u-bima', ['console.read', 'activity.read'], 6)]
  if (id === 'kampung') return [member('u-sekar', MODERATOR, 40)]
  if (id === 'rust-main') return [member('u-sekar', MODERATOR, 33), member('u-joonas', ['console.read', 'console.write', 'power', 'activity.read'], 12)]
  if (id === 'retakes-4') return [member('u-joonas', ['console.read', 'power'], 9)]
  return []
}

/** The rest: people signing in, saving files, talking to consoles. */
export function rememberPeople(at: (id: string) => MockServer) {
  const day = 1440
  remember(
    record('server.crash', 'system', 12, at('palpagos')),
    record('server.crash', 'system', 14, at('palpagos')),
    record('server.crash', 'system', 16, at('palpagos')),
    record('server.install_failed', 'system', 8, at('riverside'), { error: "The install script failed (exit code 8): ERROR! Failed to install app '380870' (Not enough disk space)" }),
    record('server.create', 'bima', 11, at('riverside'), { template_id: 'project-zomboid', node_id: 'n-sgp', owner_id: 'u-bima' }),
    record('server.create', 'mila.novak', 1, at('ficsit-1'), { template_id: 'satisfactory', node_id: 'n-sgp', owner_id: 'u-mila' }),
    record('server.settings', 'raka', 38, at('kampung'), { changed: ['variables'], variables: ['MAX_PLAYERS'] }),
    record('file.write', 'raka', 41, at('kampung'), { path: '/config/lithium.properties' }),
    record('auth.login', 'sekar', 47, undefined, { method: 'totp' }),
    record('auth.login', 'raka', 120, undefined, { method: 'password' }),
    record('server.command', 'sekar', 44, at('survival'), { command: `whitelist add ${NEWCOMER}` }),
    record('server.command', 'sekar', 43, at('survival'), { command: typed(`say Welcome ${NEWCOMER}, read /rules first please`, `say Selamat datang ${NEWCOMER}, baca /rules dulu ya`) }),
    record('server.sleep', 'system', 74, at('sekar-smp'), { minutes: 15 }),
    record('server.wake', 'system', 205, at('sekar-smp'), { player: at('sekar-smp').crowd[0] }),
    record('server.power', 'sekar', 95, at('journey-7'), { action: 'start' }),
    record('server.power', 'raka', 312, at('kampung'), { action: 'restart' }),
    record('addon.update', 'raka', 315, at('kampung'), { name: 'Lithium', from: '0.21.1', to: '0.21.2' }),
    record('auth.login', 'gilang', 310, undefined, { method: 'totp' }),
    record('auth.login', 'mila.novak', 390, undefined, { method: 'password' }),
    record('server.power', 'mila.novak', 720, at('retakes-4'), { action: 'restart' }),
    record('server.settings', 'mila.novak', 722, at('retakes-4'), { changed: ['variables'], variables: ['MAP'] }),
    record('auth.login', 'joonas', 1220, undefined, { method: 'password' }),
    record('server.command', 'raka', 1484, at('plots-2'), { command: 'gamerule doFireTick false' }),
    record('server.power', 'raka', 1490, at('plots-2'), { action: 'restart' }),
    record('addon.install', 'raka', 1496, at('plots-2'), { name: 'WorldEdit', version: '7.3.17', source: 'modrinth' }),
    record('node.online', 'system', day + 402, undefined, { node_id: 'n-home', name: 'living-room' }),
    record('node.offline', 'system', day + 409, undefined, { node_id: 'n-home', name: 'living-room' }),
    record('sftp.login', 'mila.novak', 2 * day + 100, at('survival'), { read_only: false, method: 'password' }),
    ...['pasar', 'spawn', 'hub', 'arena', 'pelabuhan'].map((name, i) => record('file.write', 'mila.novak', 2 * day + 96 - i * 0.1, at('survival'), { path: `/plugins/Essentials/warps/${name}.yml` })),
    record('addon.update', 'raka', 2 * day + 305, at('survival'), { name: 'LuckPerms', from: '5.5.0', to: '5.5.17' }),
    record('auth.login', 'bima', 2710, undefined, { method: 'password' }),
    record('server.unsuspend', 'raka', 3 * day + 10, at('retakes-4')),
    record('server.suspend', 'raka', 3 * day + 25, at('retakes-4')),
    record('server.power', 'joonas', 4350, at('midgard-3'), { action: 'start' }),
    record('server.settings', 'joonas', 4356, at('midgard-3'), { changed: ['variables'], variables: ['PRESET', 'SAVE_INTERVAL'] }),
    record('server.power', 'raka', 6180, at('survival'), { action: 'start' }),
    record('server.settings', 'raka', 6190, at('survival'), { changed: ['limits', 'variables'], variables: ['MAX_PLAYERS', 'MOTD'] }),
    record('server.power', 'raka', 6192, at('survival'), { action: 'stop' }),
    record('member.add', 'raka', 6 * day, at('survival'), { user_id: 'u-bima', username: 'bima', permissions: ['console.read', 'activity.read'] }),
    record('auth.login', 'ayu.lestari', 9400, undefined, { method: 'password' }),
    record('user.password_link', 'raka', 9460, undefined, { user_id: 'u-ayu', username: 'ayu.lestari' }),
    record('server.power', 'raka', 9940, at('rust-main'), { action: 'start' }),
    record('webhook.create', 'raka', 12 * day, undefined, { webhook_id: 'w-3', name: 'Phone' }),
    record('member.add', 'raka', 12 * day + 80, at('rust-main'), { user_id: 'u-joonas', username: 'joonas', permissions: ['console.read', 'console.write', 'power', 'activity.read'] }),
    record('database.create', 'raka', 15 * day, at('survival'), { database_id: 'd-2', name: 's_survival_coreprotect' }),
    record('member.add', 'raka', 21 * day, at('survival'), { user_id: 'u-mila', username: 'mila.novak', permissions: ['console.read', 'files.read', 'files.write'] }),
    record('user.update', 'raka', 28 * day, undefined, { user_id: 'u-tomas', username: 'tomas', changed: ['suspended'] }),
  )
  // Ordinary days: somebody signs in, looks at a console, restarts something.
  for (let d = 1; d < 9; d++) {
    const evening = d * day - int(60, 500)
    remember(record('auth.login', 'raka', evening + 6, undefined, { method: 'password' }))
    if (int(0, 2)) remember(record('auth.login', 'sekar', evening + 90, undefined, { method: 'totp' }), record('server.command', 'sekar', evening + 84, at('survival'), { command: pick(['list', 'whitelist list', typed('say Server restart tonight at 23:00', 'say Server mulai ulang nanti pukul 23:00'), 'tps']) }))
    if (int(0, 2)) remember(record('server.wake', 'system', evening + 40, at('sekar-smp'), { player: pick(at('sekar-smp').crowd) }), record('server.sleep', 'system', evening - 70, at('sekar-smp'), { minutes: 15 }))
    if (d % 3 === 0) remember(record('sftp.login', 'raka', evening - 5, at('survival'), { read_only: false, method: 'key' }), record('file.write', 'raka', evening - 9, at('survival'), { path: '/plugins/Essentials/config.yml' }))
  }
}
