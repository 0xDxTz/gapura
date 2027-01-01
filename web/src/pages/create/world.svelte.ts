import { api, ApiError, type BringWorldRequest, type World } from '$lib/api'
import { t } from '$lib/i18n'

const POLL = 1000

/**
 * The world that a new server starts with. The panel keeps the zip and the state, so a page that is opened again
 * goes on where the last one was.
 */
export class WorldChoice {
  /** Null until the panel has answered. */
  is = $state.raw<World | null>(null)
  file = $state.raw<File | null>(null)
  sent = $state(0)
  uploading = $state(false)
  error = $state('')
  /** Whether the same file again makes sense: the line broke, and nobody found fault with the file. */
  again = $state(false)
  /** The panel does not answer while it brings the world. */
  lost = $state(false)
  #abort: AbortController | null = null
  #timer: ReturnType<typeof setTimeout> | undefined
  #gone = false
  #done: (server: string) => void

  constructor(done: (server: string) => void) {
    this.#done = done
  }

  readonly preview = $derived(this.is?.state === 'ready' ? this.is.preview : undefined)
  readonly running = $derived(this.is?.state === 'running')
  /** Everything was sent; the panel reads it. */
  readonly looking = $derived(this.uploading && !!this.file && this.sent >= this.file.size)

  async load() {
    try {
      const is = await api.world.get()
      // One that is done belongs to an earlier visit.
      this.is = is.state === 'done' ? { ...is, state: 'none', preview: undefined } : is
      if (this.running) this.#watch()
    } catch {
      // Without an answer there is no such section; creating a server still works.
    }
  }

  async upload(file: File) {
    this.file = file
    this.error = ''
    const max = this.is?.max_bytes ?? 0
    if (max && file.size > max) {
      this.error = 'big'
      this.again = false
      return
    }
    this.sent = 0
    this.uploading = true
    addEventListener('beforeunload', warn)
    const abort = (this.#abort = new AbortController())
    try {
      this.is = await api.world.upload(file, { signal: abort.signal, onProgress: (sent) => (this.sent = Math.min(sent, file.size)) })
    } catch (e) {
      // What was there before the upload is gone too.
      if (this.is) this.is = { ...this.is, state: 'none', preview: undefined, error: undefined }
      if (!abort.signal.aborted) this.error = e instanceof ApiError ? e.message : t('error.internal')
      this.again = !(e instanceof ApiError && e.code === 'invalid')
    } finally {
      this.uploading = false
      removeEventListener('beforeunload', warn)
    }
  }

  cancelUpload() {
    this.#abort?.abort()
  }

  async bring(r: BringWorldRequest) {
    this.is = await api.world.bring(r)
    this.#watch()
  }

  /** Ends a run, and otherwise forgets the zip. */
  async remove() {
    await api.world.remove()
    this.error = ''
    this.is = await api.world.get()
  }

  #watch() {
    clearTimeout(this.#timer)
    this.#timer = setTimeout(async () => {
      try {
        const is = await api.world.get()
        if (this.#gone) return
        this.lost = false
        this.is = is
        if (is.state === 'done' && is.server_id) return this.#done(is.server_id)
      } catch (e) {
        this.lost = e instanceof ApiError && e.code === 'network'
      }
      if (this.running && !this.#gone) this.#watch()
    }, POLL)
  }

  /** The page closes. A run goes on without it, an upload cannot. */
  leave() {
    this.#gone = true
    clearTimeout(this.#timer)
    this.cancelUpload()
  }
}

const warn = (e: BeforeUnloadEvent) => e.preventDefault()
