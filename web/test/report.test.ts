import { readFileSync } from 'node:fs'
import { render } from 'svelte/server'
import { afterEach, expect, test, vi } from 'vitest'
import { api } from '$lib/api'
import { transport } from '$lib/api/transport'
import { i18n } from '$lib/i18n'
import { report } from '$lib/i18n/en.report'
import type { Messages } from '$lib/i18n/i18n.svelte'
import { Reporting } from '$lib/server/reporting.svelte'
import ReportText from '$lib/server/ReportText.svelte'
import { panelReport, serverReport } from '../src/mock/report'

afterEach(() => void vi.unstubAllGlobals())

test('the preview is byte for byte what lands in the clipboard, and no network request goes out before the explicit action', async () => {
  i18n.messages = { ...report } as Messages
  // Whatever could be tidied on the way: spaces, tabs, blank lines, markup, other scripts.
  const text = '**Gapura report**\n\n- a:  two  spaces\t\n\n\n- <b>x</b> &amp; "y" – é 漢\n'
  const outside = vi.fn()
  for (const name of ['fetch', 'open', 'XMLHttpRequest', 'WebSocket', 'EventSource']) vi.stubGlobal(name, outside)
  const clipboard: string[] = []
  vi.stubGlobal('navigator', { clipboard: { writeText: async (t: string) => void clipboard.push(t) }, sendBeacon: outside })
  const asked: string[] = []
  transport.fetch = async (path) => {
    asked.push(path)
    return new Response(JSON.stringify({ text, issue_url: 'https://github.com/x/y/issues/new?template=bug.yml' }))
  }

  const reporting = new Reporting(() => api.servers.report('s1'))
  await reporting.load()
  const html = render(ReportText, { props: { text: reporting.text } }).body
  const shown = /<pre[^>]*>([\s\S]*)<\/pre>/.exec(html)![1]!.replaceAll('&lt;', '<').replaceAll('&gt;', '>').replaceAll('&quot;', '"').replaceAll('&amp;', '&')
  expect(shown).toBe(text)
  expect(clipboard).toEqual([])

  expect(await reporting.copy()).toBe(true)
  expect(clipboard).toEqual([text])
  expect(asked).toEqual(['/api/servers/s1/report']) // the panel itself, once
  expect(outside).not.toHaveBeenCalled()
})

test('the report of the demo has the keys of the real one', async () => {
  vi.stubGlobal('location', { search: '', origin: 'http://demo.example' })
  const db = await import('../src/mock/data')
  const go = readFileSync(new URL('../../internal/report/report.go', import.meta.url), 'utf8')
  const keysOf = (start: string) => [...go.slice(go.indexOf(start)).split('\n}\n')[0]!.matchAll(/w\.line\("([^"]+)"/g)].map((m) => m[1])
  const keys = (text: string) => [...text.matchAll(/^- ([^:]+):/gm)].map((m) => m[1])
  const node = { ...db.nodes[0]!, server_count: 1 }
  expect(keys(panelReport('v0.1.0', node, node)).slice(4)).toEqual(keysOf('func (n Node) write('))
  const detail = db.servers[0]!.detail
  const invite = { way: 'direct', reach: 'unverified', version: '' } as never
  expect(keys(serverReport(detail, invite, [], true, []))).toEqual([...new Set(keysOf('func (s Server) write('))])
})
