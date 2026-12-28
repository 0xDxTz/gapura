/** Copies text. Panels on a LAN often run on plain http, where navigator.clipboard does not exist. */
export async function copy(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // Denied; the old way may still work.
  }
  const area = document.createElement('textarea')
  area.value = text
  area.style.cssText = 'position:fixed;opacity:0'
  const back = document.activeElement as HTMLElement | null
  // Inside an open dialog nothing outside of it can take focus.
  ;(back?.closest('dialog') ?? document.body).append(area)
  area.select()
  const done = document.execCommand('copy')
  area.remove()
  back?.focus()
  return done
}
