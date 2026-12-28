import { api, ApiError, type Addon, type AddonChange, type AddonList, type AddonProject } from '$lib/api'
import { i18n, t } from '$lib/i18n'
import type { OpenServer } from '$lib/live/server.svelte'
import { toasts } from '$lib/toasts.svelte'

/** The plugins or mods of one server, and everything that can be done with them. */
export class Shelf {
  list = $state.raw<AddonList | null>(null)
  error = $state.raw<ApiError | null>(null)
  /** Ids of add-ons and "source/project" of installs that are being worked on. */
  busy = $state.raw<ReadonlySet<string>>(new Set())
  /** Why nobody could say whether anything is newer: a source is down. */
  unchecked = $state('')
  updating = $state(false)
  /** Came along with others that are gone by now. */
  readonly unused = $derived(this.list?.items.filter((a) => a.dependency && a.needed_by && !a.needed_by.length) ?? [])
  readonly updates = $derived(this.list?.items.filter((a) => a.update && a.enabled) ?? [])
  #turn = 0

  constructor(private readonly server: OpenServer) {}

  /** What is there first, as it only needs the node; then whether anything is newer. */
  async load() {
    const mine = ++this.#turn
    try {
      const list = await api.addons.list(this.server.id)
      if (mine !== this.#turn) return
      // Keep known updates on screen until the second answer.
      const known = new Map(this.list?.items.map((a) => [a.id, a]))
      this.list = {
        ...list,
        items: list.items.map((a) => {
          const old = known.get(a.id)
          return old?.version_id === a.version_id ? { ...a, update: old.update } : a
        }),
      }
      this.error = null
      if (!list.supported || !list.items.length) return
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (mine === this.#turn && !this.list) this.error = e
      return
    }
    try {
      const newer = await api.addons.list(this.server.id, true)
      if (mine !== this.#turn) return
      this.list = newer
      this.unchecked = ''
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      // No reason to take the list away.
      if (mine === this.#turn) this.unchecked = e.message
    }
  }

  isBusy = (key: string) => this.busy.has(key)

  install(project: Pick<AddonProject, 'source' | 'id' | 'name'>, version?: string) {
    return this.#work(`${project.source}/${project.id}`, async () => {
      const change = await api.addons.install(this.server.id, { source: project.source, project_id: project.id, version_id: version })
      this.#tell(change, project.name)
    })
  }

  update(addon: Addon, version = '') {
    return this.#work(addon.id, async () => {
      const change = await api.addons.update(this.server.id, addon.id, { version_id: version })
      const now = change.items.find((a) => a.id === addon.id) ?? change.items[0]
      toasts.ok(t('addons.updated', { name: addon.name, version: now?.version ?? '' }))
      this.#warn(change)
    })
  }

  /** One after the other: they share a folder, and one that fails should not stop the rest. */
  async updateAll() {
    this.updating = true
    let done = 0
    const wanted = this.updates
    for (const addon of wanted) {
      const ok = await this.#work(addon.id, () => api.addons.update(this.server.id, addon.id, { version_id: '' }), false)
      if (ok) done++
    }
    this.updating = false
    if (done) toasts.ok(t('addons.updated.all', { n: done }))
    await this.load()
  }

  enable(addon: Addon, enabled: boolean) {
    // The switch moves at once and goes back if the panel says no.
    this.#replace({ ...addon, enabled })
    return this.#work(addon.id, () => api.addons.update(this.server.id, addon.id, { enabled })).then((ok) => ok || this.#replace(addon))
  }

  async remove(addon: Addon) {
    await api.addons.remove(this.server.id, addon.id)
    this.server.addonsChanged()
    if (this.list) this.list = { ...this.list, items: this.list.items.filter((a) => a.id !== addon.id) }
    toasts.ok(t('addons.removed', { name: addon.name }))
    void this.load()
  }

  async removeUnused() {
    const unused = this.unused
    for (const addon of unused) await api.addons.remove(this.server.id, addon.id)
    this.server.addonsChanged()
    toasts.ok(t('addons.unused.removed', { n: unused.length }))
    await this.load()
  }

  #replace(addon: Addon) {
    if (this.list) this.list = { ...this.list, items: this.list.items.map((a) => (a.id === addon.id ? addon : a)) }
  }

  /** "ViaBackwards installed, together with ViaVersion". */
  #tell({ items, warnings }: AddonChange, name: string) {
    const others = items.filter((a) => a.dependency).map((a) => a.name)
    toasts.ok(others.length ? t('addons.installed.with', { name, others: others.join(', ') }) : t('addons.installed', { name }))
    this.#warn({ items, warnings })
  }

  /** The page itself says that a restart is needed, and offers it. */
  #warn({ warnings }: AddonChange) {
    for (const warning of warnings) if (!warning.startsWith('Restart the server')) toasts.error(i18n.server(warning))
  }

  async #work(key: string, run: () => Promise<unknown>, reload = true): Promise<boolean> {
    if (this.busy.has(key)) return false
    this.busy = new Set([...this.busy, key])
    try {
      await run()
      this.server.addonsChanged()
      return true
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      toasts.error(e.message)
      return false
    } finally {
      this.busy = new Set([...this.busy].filter((k) => k !== key))
      if (reload) void this.load()
    }
  }
}
