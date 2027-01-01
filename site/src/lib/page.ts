import './common'
import './cloth'
import './console'
import { front } from './stage'

/** The front page: what moves and when, and the panel that one can use in place. */

const root = document.documentElement
const roomy = matchMedia('(min-width: 1000px) and (min-height: 600px)')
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
// Both boxes show the same system.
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

// --- The panel on the first screen ------------------------------------------
// Where there is room, a click makes the picture the real demo, in place.
const box = document.querySelector<HTMLElement>('[data-product]')!
box.querySelector('a')!.addEventListener('click', (event) => {
  // On a small screen, or for a new tab, the link does what links do.
  if (!roomy.matches || event.ctrlKey || event.metaKey || event.shiftKey) return
  event.preventDefault()
  const frame = document.createElement('iframe')
  frame.src = `${box.dataset.src}?${new URLSearchParams({ lang: root.lang, theme: 'dark', open: box.dataset.product! })}`
  frame.title = box.dataset.title!
  // The picture stays until the demo has something to show.
  addEventListener('message', (message) => {
    if (message.source === frame.contentWindow && (message.data as { gapura?: string } | null)?.gapura === 'ready') box.dataset.ready = ''
  })
  // As wide as in the picture, and made to fit: otherwise everything would jump when the two change places.
  new ResizeObserver(() => {
    const scale = box.clientWidth / Number(box.dataset.size)
    Object.assign(frame.style, { width: `${box.dataset.size}px`, height: `${box.clientHeight / scale}px`, transform: `scale(${scale})` })
  }).observe(box)
  box.append(frame)
  box.dataset.mine = ''
  scrollTo({ top: front() ?? box.getBoundingClientRect().top + scrollY - 92, behavior: calm.matches ? 'instant' : 'smooth' })
  frame.focus({ preventScroll: true })
})
