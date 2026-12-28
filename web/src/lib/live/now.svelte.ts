import { createSubscriber } from 'svelte/reactivity'

/**
 * The current time as reactive state, for "5 minutes ago". One timer for the
 * whole app, running only while something on screen reads it.
 */
class Now {
  #at = Date.now()
  #subscribe = createSubscriber((update) => {
    this.#at = Date.now()
    const timer = setInterval(() => {
      this.#at = Date.now()
      update()
    }, 10_000)
    return () => clearInterval(timer)
  })

  get at(): number {
    this.#subscribe()
    return this.#at
  }
}

export const now = new Now()
