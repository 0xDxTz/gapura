/**
 * Turns one console line into styled runs. The node has already removed every
 * control sequence except SGR (colour and weight), so that is all we parse.
 *
 * The sixteen base colours become classes that follow the theme. 256-colour and
 * RGB values keep their hue but are pulled to a readable lightness in CSS.
 */
export interface Run {
  text: string
  /** Space separated classes: "fg-1 b" */
  cls: string
  /** CSS custom properties for exact colours. */
  style: string
}

interface Pen {
  fg: string
  bg: string
  flags: Set<string>
}

const FLAGS: Record<number, string> = { 1: 'b', 2: 'dim', 3: 'i', 4: 'u', 7: 'inv', 9: 's' }
const OFF: Record<number, string[]> = { 21: ['b'], 22: ['b', 'dim'], 23: ['i'], 24: ['u'], 27: ['inv'], 29: ['s'] }

export function parse(line: string): Run[] {
  if (!line.includes('\x1b[')) return line ? [{ text: line, cls: '', style: '' }] : []
  const runs: Run[] = []
  const pen: Pen = { fg: '', bg: '', flags: new Set() }
  let from = 0
  for (const seq of line.matchAll(/\x1b\[([\d;:]*)m/g)) {
    push(runs, line.slice(from, seq.index), pen)
    apply(pen, seq[1]!)
    from = seq.index + seq[0].length
  }
  push(runs, line.slice(from), pen)
  return runs
}

/** The text alone, for searching and copying. */
export const plain = (line: string) => line.replace(/\x1b\[[\d;:]*m/g, '')

function push(runs: Run[], text: string, pen: Pen) {
  if (!text) return
  const cls = [...pen.flags]
  const style: string[] = []
  for (const [kind, value] of [['fg', pen.fg], ['bg', pen.bg]] as const) {
    if (!value) continue
    if (value.startsWith('rgb')) {
      cls.push(`${kind}-x`)
      style.push(`--${kind}:${value}`)
    } else cls.push(`${kind}-${value}`)
  }
  const run = { text, cls: cls.join(' '), style: style.join(';') }
  const last = runs.at(-1)
  if (last && last.cls === run.cls && last.style === run.style) last.text += text
  else runs.push(run)
}

function apply(pen: Pen, params: string) {
  // "38:2::r:g:b" is the ITU spelling of "38;2;r;g;b".
  const codes = params.replace(/([34]8:2):[^:;]*:(?=\d+:\d+:\d+)/g, '$1:').split(/[;:]/).map(Number)
  for (let i = 0; i < codes.length; i++) {
    const code = codes[i]!
    if (code === 0) {
      pen.fg = pen.bg = ''
      pen.flags.clear()
    } else if (FLAGS[code]) pen.flags.add(FLAGS[code])
    else if (OFF[code]) for (const flag of OFF[code]) pen.flags.delete(flag)
    else if (code >= 30 && code <= 37) pen.fg = String(code - 30)
    else if (code >= 90 && code <= 97) pen.fg = String(code - 82)
    else if (code >= 40 && code <= 47) pen.bg = String(code - 40)
    else if (code >= 100 && code <= 107) pen.bg = String(code - 92)
    else if (code === 39) pen.fg = ''
    else if (code === 49) pen.bg = ''
    else if (code === 38 || code === 48) {
      let colour = ''
      if (codes[i + 1] === 5) {
        colour = indexed(codes[i + 2] ?? 0)
        i += 2
      } else if (codes[i + 1] === 2) {
        colour = rgb(codes[i + 2], codes[i + 3], codes[i + 4])
        i += 4
      } else break // malformed: ignore the rest of this sequence
      if (code === 38) pen.fg = colour
      else pen.bg = colour
    }
  }
}

function rgb(...parts: (number | undefined)[]): string {
  return `rgb(${parts.map((n) => Math.min(255, Math.max(0, n || 0))).join(' ')})`
}

function indexed(n: number): string {
  if (n < 16) return String(n)
  if (n >= 232) return rgb(...Array<number>(3).fill(8 + (Math.min(n, 255) - 232) * 10))
  const level = (v: number) => (v === 0 ? 0 : 55 + v * 40)
  n -= 16
  return rgb(level(Math.floor(n / 36)), level(Math.floor(n / 6) % 6), level(n % 6))
}
