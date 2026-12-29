import './cloth'

/** Everything the page does by itself: theme, copying, the demo in place, and in cloth.ts the emblem. */

type Mock = { prefer(choice: { lang?: string; theme?: string }): void }
const root = document.documentElement
const lang = root.lang
let frame: HTMLIFrameElement | undefined

// --- Theme ----------------------------------------------------------------
const themes = document.querySelector<HTMLElement>('[data-themes]')
const chosen = () => root.dataset.theme ?? 'system'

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
    ;(frame?.contentWindow as { gapuraMock?: Mock } | null)?.gapuraMock?.prefer({ theme })
  })
}

// --- Copy -----------------------------------------------------------------
for (const button of document.querySelectorAll<HTMLButtonElement>('[data-copy]')) {
  const label = button.textContent
  let timer = 0
  button.setAttribute('aria-live', 'polite')
  button.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copy!)
      button.textContent = button.dataset.done!
      clearTimeout(timer)
      timer = window.setTimeout(() => (button.textContent = label), 2000)
    } catch {
      // No permission, or no https: select it, so that a key press copies it.
      getSelection()?.selectAllChildren(button.parentElement!.querySelector('code')!)
    }
  })
}

// --- Demo -----------------------------------------------------------------
const view = document.querySelector<HTMLElement>('[data-view]')!
const hero = document.querySelector<HTMLElement>('[data-hero]')!
const roomy = matchMedia('(min-width: 1000px) and (min-height: 660px)')
const calm = matchMedia('(prefers-reduced-motion: reduce)')

function run(open = '/') {
  const query = new URLSearchParams({ lang, theme: chosen(), open })
  const src = `${view.dataset.src}?${query}`
  if (frame) frame.src = src
  else {
    frame = document.createElement('iframe')
    frame.src = src
    frame.title = view.dataset.title!
    frame.className = 'waiting'
    // The picture stays until the demo has something to show, or for a while if it never says so.
    const stand = view.querySelector('.frame')!
    const show = () => {
      for (const child of [...stand.children]) if (child !== frame) child.remove()
      frame!.className = ''
    }
    addEventListener('message', (event) => {
      if (event.origin === location.origin && (event.data as { gapura?: string } | null)?.gapura === 'ready') show()
    })
    setTimeout(show, 6000)
    stand.append(frame)
    view.querySelector('[data-plate] [data-demo]')!.remove()
  }
  // Where the gate stands open: the end of the hero, or the frame itself when nothing moves.
  const moves = getComputedStyle(hero.firstElementChild!).position === 'sticky'
  const top = moves ? hero.offsetTop + hero.offsetHeight - innerHeight : view.getBoundingClientRect().top + scrollY - 24
  scrollTo({ top, behavior: calm.matches ? 'instant' : 'smooth' })
  frame.focus({ preventScroll: true })
}

for (const link of document.querySelectorAll<HTMLAnchorElement>('[data-demo]')) {
  link.addEventListener('click', (event) => {
    // On a small screen, or for a new tab, the link does what links do.
    if (!roomy.matches || event.ctrlKey || event.metaKey || event.shiftKey) {
      const to = new URL(link.href)
      to.searchParams.set('theme', chosen())
      link.href = to.href
      return
    }
    event.preventDefault()
    run(link.dataset.demo || '/')
  })
}
