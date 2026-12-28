import { api, type LoginRequest, type SetupRequest, type User } from '$lib/api'
import { whenUnauthorized } from '$lib/api/client'
import { events } from './events.svelte'
import { servers } from './servers.svelte'

class Session {
  /** False until the panel has told us who we are. */
  ready = $state(false)
  brand = $state('Gapura')
  version = $state('')
  needsSetup = $state(false)
  user = $state.raw<User | null>(null)
  /** The session ended under our feet, as opposed to a deliberate sign-out. */
  expired = $state(false)
  readonly admin = $derived(this.user?.role === 'admin')
  readonly canCreate = $derived(this.admin || (this.user?.quota.servers ?? 0) > 0)

  constructor() {
    whenUnauthorized(() => {
      if (!this.user) return
      this.expired = true
      this.#leave()
    })
    // Asking who we are tells a dead session, which ends it here too, from a dead connection.
    events.whenLost = () => void this.#check()
  }

  async #check() {
    try {
      const user = await api.account.get()
      if (this.user) this.user = user // perhaps with another role now
    } catch {
      // The connection keeps trying by itself.
    }
  }

  async boot() {
    const boot = await api.bootstrap()
    this.brand = boot.name
    this.version = boot.version
    this.needsSetup = boot.needs_setup
    if (boot.user) this.#enter(boot.user)
    this.ready = true
  }

  async login(request: LoginRequest) {
    this.#enter(await api.login(request))
  }

  async setup(request: SetupRequest) {
    const user = await api.setup(request)
    this.needsSetup = false
    this.#enter(user)
  }

  async logout() {
    await api.logout()
    this.#leave()
  }

  #enter(user: User) {
    this.user = user
    this.expired = false
    // The list first: events about servers we do not know yet would be lost. The stream
    // opens with the present state, so nothing in between is missed either.
    void servers.load(servers.all || user.role === 'admin').then(() => this.user && events.start())
  }

  #leave() {
    this.user = null
    events.stop()
    servers.clear()
  }
}

export const session = new Session()
