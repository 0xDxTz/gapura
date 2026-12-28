export interface Question {
  title: string
  /** What is lost or what happens; one or two sentences. */
  body: string
  /** The verb on the button: "Delete server". */
  action: string
  /** The other button, when "Cancel" could be taken for the action. */
  dismiss?: string
  danger?: boolean
  /** Text the person must type first, usually the thing's name. */
  type?: string
  /** Runs while the dialog stays open and busy; a failure is shown in the dialog. */
  run?: () => Promise<unknown>
}

class Confirm {
  question = $state.raw<Question | null>(null)
  #answer: ((yes: boolean) => void) | null = null

  ask(question: Question): Promise<boolean> {
    this.settle(false)
    this.question = question
    return new Promise((resolve) => (this.#answer = resolve))
  }

  settle(yes: boolean) {
    this.question = null
    this.#answer?.(yes)
    this.#answer = null
  }
}

export const confirmer = new Confirm()

/** `if (await confirm({ title, body, action, danger: true })) …` */
export const confirm = (question: Question) => confirmer.ask(question)
