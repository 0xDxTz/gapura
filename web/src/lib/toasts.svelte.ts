export interface Toast {
  id: number
  tone: 'ok' | 'bad'
  text: string
  action?: { label: string; run: () => void }
}

class Toasts {
  items = $state.raw<Toast[]>([])
  #next = 0

  /** Repeat the verb of the button: "Backup restored". */
  ok(text: string, action?: Toast['action']) {
    this.#add({ tone: 'ok', text, action })
  }
  error(text: string) {
    this.#add({ tone: 'bad', text })
  }

  dismiss(id: number) {
    this.items = this.items.filter((toast) => toast.id !== id)
  }

  #add(toast: Omit<Toast, 'id'>) {
    const id = this.#next++
    // The same message twice says nothing new; replace it so the timer restarts.
    this.items = [...this.items.filter((t) => t.text !== toast.text), { ...toast, id }].slice(-4)
  }
}

export const toasts = new Toasts()
