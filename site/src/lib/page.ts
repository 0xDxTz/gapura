import { chosen } from './common'
import './cloth'
import './console'

/** The front page: what moves and when, the steps, and the demo in place. */

const root = document.documentElement
const lang = root.lang
const roomy = matchMedia('(min-width: 1000px) and (min-height: 660px)')
const calm = matchMedia('(prefers-reduced-motion: reduce)')

// --- Motion ---------------------------------------------------------------
// A scene moves only while it is on screen; CSS holds it otherwise.
const scenes = new IntersectionObserver(
  (entries) => {
    for (const { target, isIntersecting } of entries) {
      const scene = (target as HTMLElement).dataset
      if (isIntersecting) scene.live = scene.seen = ''
      else delete scene.live
    }
  },
  { threshold: 0.2 },
)
for (const scene of document.querySelectorAll('[data-scene]')) scenes.observe(scene)

const pauses = document.querySelectorAll<HTMLButtonElement>('[data-pause]')
const names = [pauses[0]!.ariaLabel!, pauses[0]!.dataset.play!]
for (const button of pauses) {
  button.addEventListener('click', () => {
    const still = root.classList.toggle('still')
    for (const other of pauses) other.ariaLabel = other.title = names[Number(still)]!
  })
}

// --- Install --------------------------------------------------------------
// Both boxes show the same system, and so does the terminal of the first step.
const systems = document.querySelectorAll<HTMLInputElement>('[data-install] input')
for (const input of systems) {
  input.addEventListener('change', () => {
    root.dataset.os = input.value
    for (const other of systems) if (other.value === input.value) other.checked = true
  })
}

// On a phone: hand the page over to a computer. Whoever closes the sheet wanted nothing.
for (const button of document.querySelectorAll('[data-share]')) {
  button.addEventListener('click', () => void navigator.share({ title: document.title, url: `${location.origin}${location.pathname}#install` }).catch(() => {}))
}

// --- Steps ----------------------------------------------------------------
const steps = document.querySelector<HTMLElement>('[data-steps]')!
const step = [...steps.querySelectorAll<HTMLInputElement>('input')]
if (!calm.matches) {
  steps.dataset.auto = ''
  steps.addEventListener('animationend', (event) => {
    if (!(event.target as HTMLElement).matches('[data-line]')) return
    const next = step[step.findIndex((x) => x.checked) + 1]
    if (next) next.checked = true
    else delete steps.dataset.auto
  })
  // Whoever chooses a step stays there.
  steps.addEventListener('change', () => delete steps.dataset.auto)
}

// --- Sleep ----------------------------------------------------------------
// Awake at first, so that one can watch them fall asleep. A click before that wins.
const sleep = document.querySelector<HTMLElement>('[data-sleep]')!
const asleep = sleep.querySelector('input')!
if (!calm.matches) {
  asleep.checked = false
  let touched = false
  asleep.addEventListener('change', () => (touched = true))
  new IntersectionObserver(
    ([entry], watch) => {
      if (!entry!.isIntersecting) return
      watch.disconnect()
      setTimeout(() => touched || (asleep.checked = true), 1400)
    },
    { threshold: 0.7 },
  ).observe(sleep)
}

// --- Demo -----------------------------------------------------------------
const view = document.querySelector<HTMLElement>('[data-view]')!
const hero = document.querySelector<HTMLElement>('[data-hero]')!
let frame: HTMLIFrameElement | undefined

function run(open = '/') {
  const src = `${view.dataset.src}?${new URLSearchParams({ lang, theme: chosen(), open })}`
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
    view.querySelector('.here')!.remove()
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
