import type { Attachment } from 'svelte/attachments'

const GAP = 6
const EDGE = 8

/** Keeps a popover next to its anchor while it is open: below if it fits, above if not. */
export function float(anchor: () => HTMLElement | null, align: 'start' | 'end' = 'start'): Attachment<HTMLElement> {
  return (popover) => {
    const place = () => {
      const from = anchor()?.getBoundingClientRect()
      if (!from) return
      const { offsetWidth: width, offsetHeight: height } = popover
      const left = align === 'start' ? from.left : from.right - width
      const below = from.bottom + GAP
      const above = from.top - GAP - height
      const top = below + height > innerHeight - EDGE && above >= EDGE ? above : below
      popover.style.left = `${Math.max(EDGE, Math.min(left, innerWidth - EDGE - width))}px`
      popover.style.top = `${Math.max(EDGE, Math.min(top, innerHeight - EDGE - height))}px`
    }
    const toggled = (e: Event) => {
      if ((e as ToggleEvent).newState === 'open') {
        place()
        addEventListener('scroll', place, { capture: true, passive: true })
        addEventListener('resize', place)
      } else stop()
    }
    const stop = () => {
      removeEventListener('scroll', place, { capture: true })
      removeEventListener('resize', place)
    }
    popover.addEventListener('toggle', toggled)
    return () => {
      popover.removeEventListener('toggle', toggled)
      stop()
    }
  }
}
