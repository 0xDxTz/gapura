import { i18n, type Part } from '$lib/i18n'
import { tick, type Component } from 'svelte'
import { t } from '$lib/i18n'
import { toasts } from '$lib/toasts.svelte'
import { routes, type RouteName } from '../../routes'
import { fill, find, type Params } from './match'

export interface Route {
  path: string
  page: () => Promise<{ default: Component<any> }>
  /** `app`: rail around the page. `server`: that, plus the server's band and tabs. `bare`: nothing. */
  frame: 'app' | 'server' | 'bare'
  admin?: true
  /** Text it uses beyond that of its frame and of the administration. */
  texts?: readonly Part[]
}

/** The parts of the text to load with a page. */
const textsOf = ({ frame, admin, texts = [] }: Route): Part[] => [
  ...(admin ? (['admin'] as const) : []),
  ...(frame === 'server' ? (['server', 'activity'] as const) : []),
  ...texts,
]

type ParamsOf<N extends RouteName> = Params<(typeof routes)[N]['path']>
/** `true` is a parameter without a value, as in ?invite. */
type Query = Record<string, string | true | undefined>
type HrefArgs<N extends RouteName> =
  unknown extends ParamsOf<N> ? [params?: undefined, query?: Query] : [params: ParamsOf<N>, query?: Query]

interface View {
  name: RouteName | null // null: no such page
  params: Record<string, string>
  page: Component<any> | null
}

const base = import.meta.env.BASE_URL.replace(/\/$/, '')

/** With the question mark, when there is anything to ask for. */
const written = (query: URLSearchParams) => (query.size ? `?${query}`.replace(/=(?=&|$)/g, '') : '')

/** Builds a link: href('server.files', { id }, { path: '/plugins' }). */
export function href<N extends RouteName>(name: N, ...[params, query]: HrefArgs<N>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(query ?? {})) if (value) search.set(key, value === true ? '' : value)
  return base + fill(routes[name].path, (params ?? {}) as Record<string, string>) + written(search)
}

const reachable = () => fetch(`${base}/healthz`, { cache: 'no-store' }).then((res) => res.ok, () => false)

class Router {
  /** What is on screen. Changes only once the next page's code has arrived. */
  view = $state.raw<View>({ name: null, params: {}, page: null })
  query = $state.raw(new URLSearchParams())
  /** A page is being fetched. */
  loading = $state(false)
  /** False until the first page is known. */
  started = $state(false)
  readonly home = `${base}/`
  #path = ''
  #index = 0
  #turn = 0
  #guard: (() => boolean | Promise<boolean>) | null = null
  #ignorePop = false

  async start() {
    this.#index = (history.state?.index as number) ?? 0
    history.replaceState({ ...history.state, index: this.#index }, '')
    addEventListener('popstate', (e) => this.#popped(e))
    document.addEventListener('click', (e) => this.#clicked(e))
    await this.#show()
  }

  is(name: RouteName): boolean {
    return this.view.name === name
  }

  /** Goes to a url made by href(). */
  async go(to: string, { replace = false } = {}) {
    const target = new URL(to, location.href)
    if (target.pathname !== location.pathname && !(await this.#mayLeave())) return
    if (!replace) this.#index++
    history[replace ? 'replaceState' : 'pushState']({ index: this.#index }, '', target)
    await this.#show(!replace)
  }

  /** Changes filters in the address without a new history entry; undefined removes one. */
  setQuery(change: Query) {
    const next = new URLSearchParams(this.query)
    for (const [key, value] of Object.entries(change)) {
      if (value) next.set(key, value === true ? '' : value)
      else next.delete(key)
    }
    this.query = next
    history.replaceState(history.state, '', location.pathname + written(next))
  }

  /**
   * Asks before leaving the page, for unsaved changes. Returns the release:
   * `$effect(() => (dirty ? router.guard(confirmLeave) : undefined))`.
   */
  guard(ask: () => boolean | Promise<boolean>): () => void {
    this.#guard = ask
    const unload = (e: BeforeUnloadEvent) => e.preventDefault()
    addEventListener('beforeunload', unload)
    return () => {
      if (this.#guard === ask) this.#guard = null
      removeEventListener('beforeunload', unload)
    }
  }

  async #mayLeave() {
    if (this.#guard && !(await this.#guard())) return false
    this.#guard = null
    return true
  }

  async #popped(e: PopStateEvent) {
    if (this.#ignorePop) {
      this.#ignorePop = false
      return
    }
    const index = (e.state?.index as number) ?? 0
    if (this.#guard && location.pathname !== this.#path) {
      // The address has already changed; put it back while we ask.
      const delta = index - this.#index
      this.#ignorePop = true
      history.go(-delta)
      if (await this.#mayLeave()) history.go(delta)
      return
    }
    this.#index = index
    await this.#show()
  }

  /** Plain <a href> works everywhere: same-origin clicks are turned into navigation. */
  #clicked(e: MouseEvent) {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    const link = (e.target as Element).closest?.('a')
    if (!link?.href || link.target || link.hasAttribute('download')) return
    const to = new URL(link.href)
    const ours = to.origin === location.origin && (to.pathname + '/').startsWith(base + '/')
    if (!ours || to.pathname.startsWith(`${base}/api/`)) return
    e.preventDefault()
    void this.go(link.href)
  }

  async #show(fresh = false) {
    const turn = ++this.#turn
    const { pathname, search } = location
    const found = find(routes, pathname.slice(base.length) || '/')
    const name = (found?.name ?? null) as RouteName | null
    const samePage = pathname === this.#path
    let page: Component<any> | null = null
    if (name) {
      this.loading = true
      try {
        const route: Route = routes[name]
        const [module] = await Promise.all([route.page(), ...textsOf(route).map((part) => i18n.need(part))])
        page = module.default
      } catch (e) {
        // Without the panel a reload would end on the browser's error page. Stay on this one.
        if (this.started && !(await reachable())) {
          if (turn === this.#turn) {
            history.replaceState(history.state, '', this.#path + written(this.query))
            toasts.error(t('error.network'))
          }
          return
        }
        // The panel was upgraded and the old chunk is gone: a reload gets the new UI. Once.
        if (!sessionStorage.getItem('gapura.reloaded')) {
          sessionStorage.setItem('gapura.reloaded', '1')
          location.reload()
          return
        }
        throw e
      } finally {
        if (turn === this.#turn) this.loading = false
      }
      sessionStorage.removeItem('gapura.reloaded')
    }
    if (turn !== this.#turn) return // someone navigated again meanwhile
    this.#path = pathname
    this.query = new URLSearchParams(search)
    this.view = { name, params: found?.params ?? {}, page }
    this.started = true
    if (fresh && !samePage) {
      await tick()
      scrollTo(0, 0)
      // Tell screen readers a new page began, without stealing focus from a field that asked for it.
      if (document.activeElement === document.body || !document.activeElement?.closest('main')) {
        document.querySelector<HTMLElement>('main')?.focus({ preventScroll: true })
      }
    }
  }
}

export const router = new Router()
