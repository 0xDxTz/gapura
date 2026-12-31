import { emblemSpec, emblemTile } from '$lib/emblem'

/**
 * Redraws the cloth and the emblem in the header above the games when a visitor types or chooses.
 * The markup and the colours are those of web/src/lib/ui/Emblem.svelte, rendered
 * while the site was built; only what depends on the name changes here.
 */
const section = document.querySelector<HTMLElement>('[data-emblem]')!
const name = section.querySelector<HTMLInputElement>('[data-name]')!
const games = section.querySelector('fieldset')!
const meanings = JSON.parse(section.dataset.motifs!) as Record<string, string>

function draw() {
  const color = games.querySelector<HTMLInputElement>(':checked')!.value
  const spec = emblemSpec(name.value.trim() || name.defaultValue)
  const tile = emblemTile(spec)
  for (const svg of section.querySelectorAll('.banner svg')) {
    const size = (svg as SVGSVGElement).viewBox.baseVal?.width // only the square one has a size
    const pattern = svg.querySelector('pattern')!
    const scope = [...pattern.firstElementChild!.classList].filter((c) => c.startsWith('svelte-')).join(' ')
    const middle = `translate(${-tile.width / 2} ${-tile.height / 2})`
    pattern.setAttribute('width', String(tile.width))
    pattern.setAttribute('height', String(tile.height))
    pattern.setAttribute(
      'patternTransform',
      size
        ? `translate(${size / 2} ${size / 2}) rotate(${tile.rotate}) scale(${size / tile.span}) ${middle}`
        : `rotate(${tile.rotate}) scale(1.05) ${middle}`,
    )
    pattern.innerHTML = tile.shapes.map((shape) => `<path class="${shape.ink} ${scope}" d="${shape.d}"/>`).join('')
    svg.classList.remove('s0', 's1', 's2', 's3')
    svg.classList.add(`s${spec.scheme}`)
    ;(svg as SVGSVGElement).style.setProperty('--tint', color)
  }
  section.querySelector('[data-motif]')!.textContent = spec.motif.charAt(0).toUpperCase() + spec.motif.slice(1)
  section.querySelector('[data-meaning]')!.textContent = meanings[spec.motif]!
}

name.addEventListener('input', draw)
name.addEventListener('focus', () => name.select())
games.addEventListener('change', draw)
