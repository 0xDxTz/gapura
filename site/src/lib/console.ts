/** The console in the page: people talk, and it answers the visitor. Nothing is sent anywhere. */
const box = document.querySelector<HTMLElement>('[data-console]')!
const log = box.querySelector<HTMLOListElement>('[data-log]')!
const form = box.querySelector<HTMLFormElement>('[data-command]')!
const input = form.querySelector('input')!
const words = JSON.parse(box.dataset.console!) as { log: string[]; list: string; time: string; stop: string; unknown: string }
let next = log.children.length

function line(text: string, typed = false) {
  const item = document.createElement('li')
  if (typed) item.className = 'typed'
  else {
    const time = document.createElement('time')
    time.textContent = `[${new Date().toTimeString().slice(0, 8)} INFO]:`
    item.append(time, ' ')
  }
  const [, before, prize] = /^(.*?)(\[[^\]]+\])?$/.exec(text)!
  item.append(typed ? `› ${text}` : before!)
  if (prize) {
    const good = document.createElement('span')
    good.className = 'good'
    good.textContent = prize
    item.append(good)
  }
  log.append(item)
  while (log.children.length > 24) log.firstElementChild!.remove()
}

function answer(command: string) {
  const [name = '', ...rest] = command.replace(/^\//, '').split(/\s+/)
  if (name === 'list') return words.list
  if (name === 'say' && rest.length) return `[Server] ${rest.join(' ')}`
  if (command.replace(/^\//, '').startsWith('time set')) return words.time
  if (name === 'stop') return words.stop
  return words.unknown
}

function send(command: string) {
  if (!command.trim()) return
  line(command.trim(), true)
  // What the visitor asked for is read out; the chatter around it is not.
  log.setAttribute('aria-live', 'polite')
  setTimeout(() => {
    line(answer(command.trim()))
    setTimeout(() => log.setAttribute('aria-live', 'off'), 500)
  }, 260)
}

form.addEventListener('submit', (event) => {
  event.preventDefault()
  send(input.value)
  input.value = ''
})
for (const button of form.querySelectorAll<HTMLElement>('[data-say]')) button.addEventListener('click', () => send(button.dataset.say!))

const calm = matchMedia('(prefers-reduced-motion: reduce)')
setInterval(() => {
  if (calm.matches || !('live' in box.dataset) || document.documentElement.classList.contains('still') || document.hidden) return
  if (box.contains(document.activeElement) && input.value) return // Somebody is typing.
  line(words.log[next++ % words.log.length]!)
}, 2600)
