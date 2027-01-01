/** Starting a server with a world: a made-up one, whatever zip somebody chooses. Nothing of it leaves the browser. */
import type * as T from '$lib/api'
import { broadcast, runners } from './engine'
import { newId } from './random'
import { both, conflict, invalid, json, log, Problem, routes, user, type Handler, type Request } from './routes'

const DAY = 864e5
const none = (): T.World => ({ state: 'none', percent: -1, max_bytes: 16 * 2 ** 30 })
let world = none()
/** Counts runs, so that a cancelled one stops. */
let run = 0

const preview = (): T.WorldPreview => ({
  name: both('The old village', 'Desa lama'),
  version: '1.21.11',
  last_played: new Date(Date.now() - 46 * DAY).toISOString(),
  nether: true,
  end: true,
  hardcore: false,
  difficulty: 'hard',
  game_mode: 'survival',
  players: { by_account: 4, by_name: 1, owner: 'account' },
  data_packs: ['more-mob-heads.zip'],
  data_pack_count: 1,
  left_out: ['ops.json', 'plugins', 'server.properties', 'whitelist.json'],
  left_out_count: 4,
  targets: [{ template_id: 'minecraft-paper', size_bytes: 1_340_000_000 }, { template_id: 'minecraft-vanilla', size_bytes: 1_340_000_000 }],
})

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

async function bring(request: T.BringWorldRequest, r: Request) {
  const mine = ++run
  const version = world.preview!.version
  for (const [step, ms] of [['checking', 1800], ['installing', 3200], ['copying', 4200], ['finishing', 500]] as const) {
    for (let part = 0; part < 10; part++) {
      world = { ...world, step, percent: step === 'checking' || step === 'copying' ? part * 10 : -1 }
      await wait(ms / 10)
      if (mine !== run) return
    }
  }
  const variables = { ...request.server.variables, VERSION: version, JAVA_VERSION: '21' }
  const made = (await (routes['POST /api/servers']!({ ...r, body: { ...request.server, variables } }) as Response).json()) as T.ServerDetail
  const runner = runners.get(made.id)!
  log('server.world', { world: world.preview!.name, version }, runner)
  world = { ...none(), state: 'done', percent: 100, server_id: made.id }
  broadcast({ type: 'server_created', server_id: made.id })
}

export const worldRoutes: Record<string, Handler> = {
  'GET /api/world': () => (user(), world),
  'PUT /api/world': async ({ raw }) => {
    const { role, quota } = user()
    if (role !== 'admin' && !quota.servers) throw new Problem(403, 'quota_exceeded', 'This account may not create servers. Ask an admin.')
    if (world.state === 'running') throw conflict('Your last world is still being brought over. Wait until that is done, or cancel it.')
    world = none()
    const head = raw instanceof Blob ? await raw.slice(0, 2).text() : ''
    if (head !== 'PK') throw new Problem(400, 'invalid', 'This is not a zip file, or it is damaged. Pack the world as zip and try again.')
    world = { ...none(), revision: newId(), state: 'ready', expires_at: new Date(Date.now() + DAY).toISOString(), preview: preview() }
    return world
  },
  'DELETE /api/world': ({ query }) => {
    user()
    if (world.revision && (query.get('revision') ?? '') !== world.revision) throw conflict('Another world was uploaded since, maybe in another tab, so nothing was deleted. Look at it again first.')
    if (world.state === 'running') {
      run++
      world = { ...world, state: 'ready', step: undefined, percent: -1, error: 'Cancelled. Nothing was left behind.' }
    } else world = none()
  },
  'POST /api/world/server': (r) => {
    user()
    const body = r.body as T.BringWorldRequest
    if (world.state !== 'ready') throw conflict('Upload the zip with your world first.')
    if (body.revision !== world.revision) throw conflict('This is not the world you looked at: another one was uploaded since, maybe in another tab. Look at it again before you go on.')
    const wrong: Record<string, string> = {}
    if (!body.server.name.trim()) wrong.name = 'Enter a name.'
    if (body.server.variables.EULA !== 'true') wrong['variables.EULA'] = 'You need to accept this to continue.'
    if (!body.accept_data_packs) wrong.accept_data_packs = 'You need to accept this to continue.'
    if (Object.keys(wrong).length) throw invalid(wrong)
    world = { ...world, state: 'running', step: 'checking', percent: 0, error: undefined }
    void bring(body, r)
    return json(202, world)
  },
}
