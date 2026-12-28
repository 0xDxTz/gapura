/** Backup storage, database hosts, SSH keys, password links and imports of the mock. */
import type * as T from '$lib/api'
import * as db from './data'
import { addRunner, broadcast, runners } from './engine'
import { ago, int, newId, nowIso } from './random'
import { accepted, admin, conflict, find, invalid, json, log, missing, need, Problem, user, type Handler } from './routes'

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms))

// ---------- backup storage ----------

const NO_STORAGE: T.BackupStorage = { configured: false, endpoint: '', region: '', bucket: '', prefix: '', path_style: false, access_key: '', default: false }
let storage: T.BackupStorage = { ...NO_STORAGE }

async function checkStorage(body: T.SaveBackupStorageRequest) {
  const wrong: Record<string, string> = {}
  if (!/^https?:\/\/\S+/.test(body.endpoint)) wrong.endpoint = 'Must be a complete http:// or https:// address.'
  if (!body.bucket) wrong.bucket = 'Enter the name of the bucket.'
  if (!body.access_key) wrong.access_key = 'Enter the access key.'
  if (!body.secret_key && !storage.configured) wrong.secret_key = 'Enter the secret key.'
  if (Object.keys(wrong).length) throw invalid(wrong)
  await wait(900)
  if (body.secret_key === 'wrong') throw new Problem(400, 'invalid', 'The storage refused the keys (SignatureDoesNotMatch).', { secret_key: 'The storage refused these keys.' })
}

// ---------- database hosts ----------

const hosts: T.DatabaseHost[] = [
  { id: 'db-jkt', name: 'jakarta-db', host: '10.0.0.5', port: 3306, username: 'gapura', public_host: 'db.gapura.example', max_databases: 50, databases: 3, leftover: 0, created_at: ago(40 * 1440) },
]
async function checkHost(body: T.SaveDatabaseHostRequest, old?: T.DatabaseHost) {
  const wrong: Record<string, string> = {}
  if (!body.name.trim()) wrong.name = 'Enter a name.'
  if (hosts.some((h) => h !== old && h.name === body.name)) wrong.name = 'Already in use.'
  if (!body.host.trim()) wrong.host = 'Enter the host name or IP address of the database server.'
  if (!body.username) wrong.username = 'Enter the username.'
  if (!body.password && !old) wrong.password = 'Enter the password.'
  if (Object.keys(wrong).length) throw invalid(wrong)
  await wait(700)
  if (body.password === 'wrong') throw new Problem(400, 'invalid', 'The database server refused the login.', { password: 'Not accepted by the database server.' })
}

// ---------- SSH keys ----------

let sshKeys: T.SSHKey[] = [
  { id: 'ssh-1', name: 'raka@laptop', type: 'ssh-ed25519', fingerprint: 'SHA256:uNiVztksCsDhcc0u9e8BrRJ0ZWEvsVvVvQ7m1nZQ0gE', created_at: ago(63 * 1440), last_used_at: ago(130) },
]

// ---------- password links ----------

const links = new Map<string, { user: string; until: number }>([['demo', { user: 'u-ayu', until: Date.now() + 864e5 }]])
const linkFor = (token: string) => {
  const link = links.get(token)
  const person = link && link.until > Date.now() && db.users.find((u) => u.id === link.user)
  if (!person) throw new Problem(404, 'not_found', 'This link has expired or was already used. Ask an admin for a new one.')
  return person
}

// ---------- imports ----------

const person = (source_id: string, username: string, admin = false): T.ImportUser => {
  const here = db.users.find((u) => u.username === username)
  return { source_id, username, email: `${username}@example.com`, admin, user_id: here?.id, state: here ? 'exists' : 'new' }
}
const coming = (source_id: string, name: string, owner: string, egg: string, template_id: string, memory_mb: number, disk_mb: number, more: Partial<T.ImportServer> = {}): T.ImportServer => ({
  source_id, name, owner, egg, template_id, template_name: db.templates.find((t) => t.id === template_id)?.name ?? egg, node: 'node-01', memory_mb, disk_mb,
  databases: 0, running: true, converted: false, warnings: [], state: 'new', percent: -1, ...more,
})
const plan = (url: string, files: boolean): T.Import => ({
  id: newId(), url, panel: 'pterodactyl', panel_version: '1', can_files: files, state: 'planned', created_at: nowIso(),
  users: [person('1', 'raka', true), person('2', 'sekar'), person('5', 'laras.w'), person('8', 'yoga'), person('9', 'dimas')],
  servers: [
    coming('11', 'Skyblock', 'laras.w', 'Paper', 'minecraft-paper', 6144, 20480),
    coming('12', 'Lobby', 'laras.w', 'Paper', 'minecraft-paper', 2048, 5120),
    coming('14', 'Kerajaan', 'yoga', 'Valheim', 'valheim', 4096, 10240, { warnings: ['It is running there. Files may change while they are packed, so stop it first for a clean copy.'] }),
    coming('17', 'Nusantara RP', 'sekar', 'FiveM', 'fivem', 8192, 40960, { databases: 2, converted: true, warnings: ['Its 2 databases stay where they are. Export them there, create new ones here and import the data.', 'It has its own start command there, which cannot be converted. Compare the start command here before you start it.'] }),
    coming('21', 'Old factory', 'dimas', 'Factorio', 'factorio', 2048, 8192, { running: false }),
  ],
  warnings: [
    'The old panel is only read. The one exception: for each server whose files you bring over, a temporary archive is made there, downloaded and deleted again.',
    'Passwords cannot be taken over. New accounts get none that works; afterwards, hand out a password link for each under Users.',
    'Everybody becomes an ordinary user here, also the administrators of the old panel.',
    'Backups that the old panel made stay there, as do API keys, SSH keys and two-factor codes of its users.',
    'Players need the new address of each server, unless you point its old name to this machine.',
    'New servers are not started. Stop a server on the old panel before you start it here, so that nobody plays on both.',
  ],
})
const imports: T.Import[] = []

/** One server after another, as slow as it is nice to watch. The one called "Kerajaan" fails the first time. */
async function run(job: T.Import, choices: T.ImportServerChoice[]) {
  for (const choice of choices) {
    const s = job.servers.find((x) => x.source_id === choice.source_id)!
    if (job.state !== 'running') return
    const again = !!s.error
    s.state = 'creating'
    s.error = undefined
    await wait(1100)
    if (choice.files) {
      for (const state of ['packing', 'copying']) {
        s.state = state
        for (s.percent = state === 'packing' ? -1 : 0; s.percent < 100; s.percent += state === 'packing' ? 101 : int(9, 21)) {
          await wait(state === 'packing' ? 1600 : 450)
          if ((job.state as string) !== 'running') return
          if (state === 'copying' && s.percent > 40 && s.name === 'Kerajaan' && !again) {
            s.error = 'The other panel closed the connection while the archive was being copied. Check that its machine is up, then try again.'
            break
          }
        }
        if (s.error) break
      }
    }
    s.percent = -1
    if (s.error) {
      s.state = 'failed'
      continue
    }
    const t = db.templates.find((x) => x.id === s.template_id) ?? db.templates[0]!
    const owner = db.users.find((u) => u.username === s.owner) ?? db.users[0]!
    const made = db.makeServer({ id: newId(), name: s.name, template: t.id, node: choice.node_id || 'n-sgp', owner: owner.id, state: 'offline', port: int(26000, 27900), mem: s.memory_mb, cpuLimit: 0, disk: s.disk_mb })
    Object.assign(addRunner(made), { members: [], backups: [], schedules: [] })
    s.server_id = made.detail.id
    s.state = 'done'
    broadcast({ type: 'server_created', server_id: made.detail.id })
  }
  if (job.state === 'running') job.state = job.servers.some((s) => s.state === 'failed') ? 'failed' : 'done'
}

export const adminRoutes: Record<string, Handler> = {
  // Also by id, so that every state can be looked at.
  'GET /api/public/status/:slug': ({ params }): T.PublicStatus => {
    const server = [...runners.values()].find((r) => r.s.detail.public_status.slug === params.slug || r.id === params.slug)?.s
    if (!server) throw missing('Server')
    const { name, game, color, emblem, state, address, stats, public_status } = server.detail
    const players = state === 'running' ? stats?.players : undefined
    return {
      name, game, color, emblem, address, updated_at: nowIso(),
      state: (state === 'running' ? 'online' : state === 'starting' || state === 'sleeping' ? state : 'offline') as T.State,
      players: players && { ...players, names: public_status.show_players ? players.names : undefined },
    }
  },

  'GET /api/backup-storage': () => (admin(), storage),
  'PUT /api/backup-storage': async ({ body }) => {
    admin()
    await checkStorage(body)
    const { secret_key: _, ...rest } = body as T.SaveBackupStorageRequest
    return (storage = { ...rest, configured: true })
  },
  'POST /api/backup-storage/test': async ({ body }) => (admin(), await checkStorage(body)),
  'DELETE /api/backup-storage': () => {
    admin()
    if ([...runners.values()].some((r) => r.backups.some((b) => b.location === 's3'))) throw conflict('Backups are still kept there. Delete them first.')
    storage = { ...NO_STORAGE }
  },

  'GET /api/database-hosts': () => (admin(), hosts),
  'POST /api/database-hosts': async ({ body }) => {
    admin()
    await checkHost(body)
    const { password: _, ...rest } = body as T.SaveDatabaseHostRequest
    const made: T.DatabaseHost = { ...rest, id: newId(), databases: 0, leftover: 0, created_at: nowIso() }
    hosts.push(made)
    return json(201, made)
  },
  'PATCH /api/database-hosts/:hid': async ({ params, body }) => {
    admin()
    const target = find(hosts, params.hid!, 'Database host')
    await checkHost(body, target)
    const { password: _, ...rest } = body as T.SaveDatabaseHostRequest
    return Object.assign(target, rest)
  },
  'DELETE /api/database-hosts/:hid': ({ params }) => {
    admin()
    const target = find(hosts, params.hid!, 'Database host')
    if (target.databases) throw conflict('Servers still have databases on this host. Delete those first.')
    hosts.splice(hosts.indexOf(target), 1)
  },

  'GET /api/account/ssh-keys': () => (user(), sshKeys),
  'POST /api/account/ssh-keys': ({ body }) => {
    user()
    const [type = '', data = '', ...comment] = String(body.public_key ?? '').trim().split(/\s+/)
    if (/PRIVATE KEY/.test(body.public_key)) throw invalid({ public_key: 'This is a private key. Never share it; paste the .pub file instead.' })
    if (!/^(ssh-(ed25519|rsa)|ecdsa-\S+|sk-\S+)$/.test(type) || data.length < 40) throw invalid({ public_key: 'This is not an SSH public key. It starts with ssh-ed25519 or ssh-rsa.' })
    const made: T.SSHKey = { id: newId(), name: body.name?.trim() || comment.join(' ') || 'SSH key', type, fingerprint: `SHA256:${newId()}${newId()}${newId()}abcdefg`, created_at: nowIso() }
    sshKeys = [made, ...sshKeys]
    return json(201, made)
  },
  'DELETE /api/account/ssh-keys/:kid': ({ params }) => {
    user()
    if (!sshKeys.some((k) => k.id === params.kid)) throw missing('SSH key')
    sshKeys = sshKeys.filter((k) => k.id !== params.kid)
  },

  'POST /api/users/:uid/password-link': ({ params }): T.PasswordLink => {
    admin()
    const target = find(db.users, params.uid!, 'User')
    const token = newId() + newId()
    links.set(token, { user: target.id, until: Date.now() + 864e5 })
    log('user.password_link', { user_id: target.id, username: target.username })
    return { url: `${location.origin}${import.meta.env.BASE_URL}password?token=${token}`, expires_at: new Date(Date.now() + 864e5).toISOString() }
  },
  'GET /api/auth/password-link': ({ query }): T.PasswordLinkInfo => ({ username: linkFor(query.get('token') ?? '').username }),
  'POST /api/auth/password-link': ({ body }) => {
    linkFor(body.token)
    if ((body.password ?? '').length < 10) throw invalid({ password: 'Use at least 10 characters.' })
    links.delete(body.token)
  },

  'GET /api/imports': () => (admin(), imports),
  'POST /api/imports': async ({ body }) => {
    admin()
    const wrong: Record<string, string> = {}
    if (!/^https?:\/\/\S+/.test(body.url)) wrong.url = 'Must be a complete http:// or https:// address.'
    need(body.application_key, 'application_key', 'Enter the application key.')
    if (!body.application_key.startsWith('ptla_')) wrong.application_key = 'An application key starts with ptla_.'
    if (body.client_key && !body.client_key.startsWith('ptlc_')) wrong.client_key = 'A client key starts with ptlc_.'
    if (Object.keys(wrong).length) throw invalid(wrong)
    await wait(1400)
    const made = plan(body.url.replace(/\/+$/, ''), !!body.client_key)
    imports.unshift(made)
    return json(201, made)
  },
  'GET /api/imports/:iid': ({ params }) => (admin(), structuredClone(find(imports, params.iid!, 'Import'))),
  'POST /api/imports/:iid/run': ({ params, body }: { params: Record<string, string>; body: T.RunImportRequest }) => {
    admin()
    const job = find(imports, params.iid!, 'Import')
    if (job.state === 'running') throw conflict('This import is already running.')
    job.state = 'running'
    for (const u of job.users) {
      if (u.state !== 'new' || !body.users.includes(u.source_id)) continue
      const made = { ...db.users[3]!, id: newId(), username: u.username, email: u.email, created_at: nowIso(), last_login_at: undefined }
      db.users.push(made)
      Object.assign(u, { state: 'created', user_id: made.id })
    }
    for (const s of job.servers) {
      const choice = body.servers.find((c) => c.source_id === s.source_id)
      if (choice?.template_id) Object.assign(s, { template_id: choice.template_id, template_name: db.templates.find((t) => t.id === choice.template_id)?.name })
      if (choice) s.state = 'waiting'
      else if (s.state === 'new') s.state = 'skipped'
    }
    void run(job, body.servers)
    return accepted()
  },
  'DELETE /api/imports/:iid': ({ params }) => {
    admin()
    const job = find(imports, params.iid!, 'Import')
    if (job.state !== 'running') return void imports.splice(imports.indexOf(job), 1)
    job.state = 'cancelled'
    for (const s of job.servers) if (!['done', 'failed', 'skipped'].includes(s.state)) s.state = 'skipped'
  },
}
