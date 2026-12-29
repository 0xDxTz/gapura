import { repo } from '../data/site'

const escape = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

/** Turns the little markup that copy may use into HTML: `code`, **bold**, [text](address). */
export const rich = (text: string): string =>
  escape(text)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_, label: string, href: string) => {
      const to = href.startsWith('repo:') ? repo(href.slice(5)) : href
      return `<a href="${to}">${label}</a>`
    })
