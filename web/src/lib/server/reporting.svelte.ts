import { ApiError, type Report } from '$lib/api'
import { copy } from '$lib/clipboard'

/** What the dialog shows is what it copies: both are `text`, as the panel sent it. */
export class Reporting {
  report = $state.raw<Report | null>(null)
  error = $state.raw<ApiError | null>(null)
  readonly text = $derived(this.report?.text ?? '')

  constructor(readonly ask: () => Promise<Report>) {}

  async load() {
    try {
      this.report = await this.ask()
      this.error = null
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      this.error = e
    }
  }

  copy = () => copy(this.text)
}
