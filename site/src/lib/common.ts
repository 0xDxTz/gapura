/** What every page does by itself: the theme, and copying. */
export type Mock = { prefer(choice: { lang?: string; theme?: string }): void }
const root = document.documentElement
export const chosen = () => root.dataset.theme ?? 'system'

// --- Theme ----------------------------------------------------------------
const themes = document.querySelector<HTMLElement>('[data-themes]')

/** <picture> only knows the theme of the system, so a choice is written into its sources. */
function pictures() {
  for (const source of document.querySelectorAll<HTMLSourceElement>('[data-scheme]')) {
    source.media = { system: '(prefers-color-scheme: dark)', dark: 'all', light: 'not all' }[chosen()]!
  }
}
if (chosen() !== 'system') pictures()

if (themes) {
  const input = themes.querySelector<HTMLInputElement>(`[value=${chosen()}]`)
  if (input) input.checked = true
  themes.addEventListener('change', (event) => {
    const theme = (event.target as HTMLInputElement).value
    if (theme === 'system') delete root.dataset.theme
    else root.dataset.theme = theme
    try {
      localStorage.setItem('site.theme', theme) // "gapura." belongs to the demo, which shares our storage
    } catch {
      // Applies to this visit only.
    }
    pictures()
    const demo = document.querySelector<HTMLIFrameElement>('[data-view] iframe')?.contentWindow as { gapuraMock?: Mock } | null | undefined
    demo?.gapuraMock?.prefer({ theme })
  })
}

// --- Copy -----------------------------------------------------------------
const said = document.createElement('p')
said.className = 'sr'
said.setAttribute('role', 'status')
document.body.append(said)

for (const button of document.querySelectorAll<HTMLButtonElement>('[data-copy]')) {
  const label = button.querySelector('[data-label]')
  const words = label?.textContent
  let timer = 0
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copy!)
      button.dataset.copied = ''
      said.textContent = button.dataset.done!
      if (label) label.textContent = button.dataset.done!
      clearTimeout(timer)
      timer = window.setTimeout(() => {
        delete button.dataset.copied
        said.textContent = ''
        if (label) label.textContent = words!
      }, 2000)
    } catch {
      // No permission, or no https: select it, so that a key press copies it.
      const text = button.parentElement!.querySelector('code, pre')
      if (text) getSelection()?.selectAllChildren(text)
    }
  })
}
