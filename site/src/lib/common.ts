/** What every page does by itself: the theme, and copying. */
const root = document.documentElement
const chosen = () => root.dataset.theme ?? 'system'

// --- Theme ----------------------------------------------------------------
const themes = document.querySelector<HTMLElement>('[data-themes]')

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
