import { mount } from 'svelte'
import App from './App.svelte'
import { i18n } from './lib/i18n'
import './styles/global.css'

// Not a top-level await: the chunks loaded here import from this one, and each
// would wait for the other forever.
async function start() {
  if (__MOCK__) (await import('./mock')).install()
  // Production serves status.html for these addresses; everywhere else this page stands in for it.
  if (__KIT__ && /\/status\/[^/]+\/?$/.test(location.pathname)) return void (await import('./status/main'))
  await i18n.boot()
  mount(App, { target: document.getElementById('app')! })
}

void start()
