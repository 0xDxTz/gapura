import { ApiError } from '$lib/api'
import { t } from '$lib/i18n'

/**
 * State of one form submission. Bind `fields.x` to <Field error>, `message` to
 * <FormError>, `busy` to the submit button:
 *
 *   const form = new Form()
 *   <form onsubmit={form.submit(async () => { await api…; toasts.ok(…) })}>
 */
export class Form {
  busy = $state(false)
  message = $state('')
  fields = $state.raw<Record<string, string>>({})
  /** The last failure, for forms that react to a specific code. */
  error = $state.raw<ApiError | null>(null)

  submit(run: () => Promise<unknown>) {
    return (e?: Event) => {
      e?.preventDefault()
      void this.run(run)
    }
  }

  async run(run: () => Promise<unknown>): Promise<boolean> {
    if (this.busy) return false
    this.busy = true
    this.reset()
    try {
      await run()
      return true
    } catch (e) {
      if (!(e instanceof ApiError)) {
        this.message = t('error.internal')
        throw e
      }
      this.error = e
      this.fields = e.fields
      // With a message at the field there is no need to repeat it above the form.
      this.message = Object.keys(e.fields).length ? '' : e.message
      return false
    } finally {
      this.busy = false
    }
  }

  reset() {
    this.message = ''
    this.fields = {}
    this.error = null
  }
}
