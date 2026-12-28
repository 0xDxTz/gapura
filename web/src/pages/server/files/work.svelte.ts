import { api, ApiError } from '$lib/api'
import { t } from '$lib/i18n'
import { toasts } from '$lib/toasts.svelte'

const AT_ONCE = 3

export type JobState = 'waiting' | 'running' | 'done' | 'failed'

/** One upload, or one operation of the node that can take minutes (copy, compress, extract). */
export class Job {
  state = $state<JobState>('waiting')
  sent = $state(0)
  error = $state('')
  readonly abort = new AbortController()

  constructor(
    readonly kind: 'upload' | 'copy' | 'compress' | 'extract',
    readonly path: string,
    readonly file?: File,
  ) {}
  get size() {
    return this.file?.size ?? 0
  }
}

/**
 * Uploads and long operations of one server. They belong to no page: leaving
 * the Files tab does not stop them, and coming back shows how far they are.
 */
export class Work {
  jobs = $state.raw<Job[]>([])
  /** Of the present batch of uploads. */
  count = $state(0)
  done = $state(0)
  bytes = $state(0)
  sent = $state(0)
  since = 0
  #changed = new Set<(path: string) => void>()

  constructor(readonly server: string) {}

  // Not $derived: those die with the page that happened to make this object.
  get busy() {
    return this.jobs.some((j) => j.state === 'running' || j.state === 'waiting')
  }
  get uploading() {
    return this.jobs.some((j) => j.kind === 'upload' && (j.state === 'running' || j.state === 'waiting'))
  }

  /** How much of the uploads has arrived, 0 to 1. */
  get share() {
    return this.bytes ? this.sent / this.bytes : 0
  }

  /** Tells which path has just been written. */
  onChange(listener: (path: string) => void): () => void {
    this.#changed.add(listener)
    return () => this.#changed.delete(listener)
  }
  #tell(path: string) {
    for (const listener of this.#changed) listener(path)
  }

  upload(files: { path: string; file: File }[]) {
    if (!this.uploading) {
      this.count = this.done = this.bytes = this.sent = 0
      this.since = Date.now()
    }
    const jobs = files.map(({ path, file }) => new Job('upload', path, file))
    this.count += jobs.length
    this.bytes += jobs.reduce((n, j) => n + j.size, 0)
    this.jobs = [...this.jobs, ...jobs]
    this.#pump()
  }

  /** Runs an operation on the node. Rejects like the request does. */
  async run(kind: Exclude<Job['kind'], 'upload'>, path: string, start: () => Promise<unknown>) {
    const job = new Job(kind, path)
    job.state = 'running'
    this.jobs = [...this.jobs, job]
    this.#watch()
    try {
      await start()
      this.#tell(path)
    } finally {
      this.dismiss(job)
    }
  }

  cancel(job: Job) {
    job.abort.abort()
    if (job.state !== 'running') this.#forget(job)
  }

  cancelAll() {
    const waiting = new Set(this.jobs.filter((j) => j.state === 'waiting'))
    this.count -= waiting.size
    for (const job of waiting) this.bytes -= job.size
    this.jobs = this.jobs.filter((j) => !waiting.has(j))
    for (const job of this.jobs) if (job.kind === 'upload' && job.state === 'running') job.abort.abort()
  }

  retry(job: Job) {
    this.dismiss(job)
    this.upload([{ path: job.path, file: job.file! }])
  }

  dismiss(job: Job) {
    this.jobs = this.jobs.filter((j) => j !== job)
    this.#watch()
  }

  #forget(job: Job) {
    this.count--
    this.bytes -= job.size
    this.sent -= job.sent
    this.dismiss(job)
  }

  #pump() {
    this.#watch()
    let running = this.jobs.filter((j) => j.kind === 'upload' && j.state === 'running').length
    for (const job of this.jobs) {
      if (running >= AT_ONCE) break
      if (job.kind !== 'upload' || job.state !== 'waiting') continue
      running++
      void this.#send(job)
    }
  }

  async #send(job: Job) {
    job.state = 'running'
    try {
      await api.files.write(this.server, job.path, job.file!, {
        signal: job.abort.signal,
        onProgress: (sent) => this.#progress(job, sent),
      })
      this.#progress(job, job.size)
      job.state = 'done'
      this.done++
      this.dismiss(job)
      this.#tell(job.path)
    } catch (e) {
      if (job.abort.signal.aborted) this.#forget(job)
      else {
        this.count--
        this.bytes -= job.size
        this.sent -= job.sent
        job.sent = 0
        job.error = e instanceof ApiError ? e.message : t('error.internal')
        job.state = 'failed'
      }
    }
    this.#pump()
    if (!this.uploading && this.done) {
      toasts.ok(t('files.upload.done', { n: this.done }))
      this.done = 0
    }
  }

  #progress(job: Job, sent: number) {
    // Browsers count headers too on some requests; a file is never more than itself.
    sent = Math.min(sent, job.size)
    this.sent += sent - job.sent
    job.sent = sent
  }

  /** The browser asks before closing the tab while something would be lost. */
  #watch() {
    removeEventListener('beforeunload', warn)
    if (this.jobs.some((j) => j.state === 'running' || j.state === 'waiting')) addEventListener('beforeunload', warn)
  }
}

const warn = (e: BeforeUnloadEvent) => e.preventDefault()

const all = new Map<string, Work>()
export function workOf(server: string): Work {
  let work = all.get(server)
  if (!work) all.set(server, (work = new Work(server)))
  return work
}
