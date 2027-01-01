/**
 * The first screen while it holds the page (Hero.astro): how far one has scrolled
 * through it says where stone, words and panel are. They have weight: they
 * follow with a short delay and come to rest exactly where they belong. This reads
 * the scrolling and never changes it.
 */
const section = document.querySelector<HTMLElement>('[data-hold]')!
const find = (name: string) => section.querySelector<HTMLElement>(`[data-${name}]`)!
const [stage, words, view, dusk, left, right] = [find('stage'), find('words'), find('view'), find('dusk'), find('stone=left'), find('stone=right')]
/** The same condition as in the styles. */
const may = matchMedia('(min-height: 560px) and ((min-aspect-ratio: 1/1) or (max-width: 699px)) and (prefers-reduced-motion: no-preference)')

/**
 * Milliseconds until about two thirds of the way are made up. Near the end there is
 * hardly any delay left, or panel and page would part for a moment where the page takes over.
 */
const weight = (goal: number) => 20 + 110 * (1 - goal ** 3)
const smooth = (x: number) => x * x * (3 - 2 * x)
const clamp = (x: number) => Math.min(1, Math.max(0, x))

/** Pixels one scrolls while the stage stands; 0 when it does not. */
let hold = 0
/** From the layout: how far the panel rises, how large it gets, how far each half of the gate goes. */
let rise = 0, grow = 1, part = 0
let at = 0, last = 0, frame = 0, rest = 0

function measure() {
  hold = may.matches ? section.offsetHeight - stage.offsetHeight : 0
  if (!hold) {
    for (const element of [words, view, dusk, left, right]) element.removeAttribute('style')
    return
  }
  const style = getComputedStyle(section)
  const size = (name: string) => parseFloat(style.getPropertyValue(name))
  const width = view.offsetWidth
  grow = Math.min(size('--grow'), (innerWidth - 16) / width)
  rise = view.offsetTop - document.querySelector('header')!.offsetHeight - size('--gap')
  // Until its edge stands a little beside the panel.
  part = Math.max(0, (width * grow) / 2 + 12 - (right.offsetLeft - stage.offsetWidth / 2))
  at = clamp(scrollY / hold)
  draw()
}

function draw() {
  // It starts from rest, and at the end the panel moves as fast as the page that takes over: no jerk when the stage lets go.
  const up = rise * at ** Math.max(1, hold / rise)
  const open = part * smooth(at ** 1.25)
  words.style.transform = `translate3d(0, ${-1.3 * up}px, 0)`
  words.style.opacity = String(1 - smooth(clamp((at - 0.12) / 0.6)))
  view.style.transform = `translate3d(0, ${-up}px, 0) scale(${1 + (grow - 1) * smooth(at)})`
  dusk.style.opacity = String(0.5 * smooth(at))
  left.style.transform = `translate3d(${-open}px, 0, 0)`
  right.style.transform = `translate3d(${open}px, 0, 0)`
}

function follow(now: number) {
  const goal = clamp(scrollY / hold)
  at += (goal - at) * (1 - Math.exp(-Math.min(now - last, 50) / weight(goal)))
  last = now
  // Less than a third of a pixel away: there.
  if (Math.abs(goal - at) * hold < 0.3) at = goal
  draw()
  frame = at === goal ? 0 : requestAnimationFrame(follow)
}

addEventListener('scroll', () => {
  if (!hold) return
  // When all is quiet the panel is drawn once more at its new size, so that its text is sharp again. That takes too long for a frame in between.
  clearTimeout(rest)
  rest = window.setTimeout(() => (view.style.willChange = 'auto'), 300)
  if (frame || clamp(scrollY / hold) === at) return
  view.style.willChange = ''
  last = performance.now()
  frame = requestAnimationFrame(follow)
}, { passive: true })
// Whoever reaches the buttons with the keyboard sees them.
words.addEventListener('focusin', () => at > 0.3 && scrollTo({ top: 0 }))
may.addEventListener('change', measure)
new ResizeObserver(measure).observe(stage)
measure()

/** Where the panel is in front and the page goes on, or null when nothing holds it. */
export const front = () => (hold ? section.offsetTop + hold : null)
