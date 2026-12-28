import { MediaQuery } from 'svelte/reactivity'

export type ThemeChoice = 'system' | 'light' | 'dark'

const KEY = 'gapura.theme' // plain string: public/theme.js reads it before first paint
const systemDark = new MediaQuery('(prefers-color-scheme: dark)')

function stored(): ThemeChoice {
  try {
    const value = localStorage.getItem(KEY)
    return value === 'light' || value === 'dark' ? value : 'system'
  } catch {
    return 'system'
  }
}

class Theme {
  choice = $state<ThemeChoice>(stored())
  readonly current = $derived(this.choice === 'system' ? (systemDark.current ? 'dark' : 'light') : this.choice)

  set(choice: ThemeChoice) {
    this.choice = choice
    if (choice === 'system') delete document.documentElement.dataset.theme
    else document.documentElement.dataset.theme = choice
    try {
      localStorage.setItem(KEY, choice)
    } catch {
      // Applies to this visit only.
    }
  }
}

export const theme = new Theme()
