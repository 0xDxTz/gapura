import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { EditorView } from '@codemirror/view'
import { tags as is } from '@lezer/highlight'

/** The editor in the panel's own materials. Every colour is a token, so both themes come for free. */
const view = EditorView.theme({
  '&': { height: '100%', color: 'var(--ink)', backgroundColor: 'var(--surface)', fontSize: 'var(--t-13)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: 'var(--mono)', fontFeatureSettings: "'calt' 0", lineHeight: '1.62', overscrollBehavior: 'contain' },
  '.cm-content': { padding: '10px 0', caretColor: 'var(--gold-ink)' },
  '.cm-line': { padding: '0 16px 0 10px' },
  '.cm-cursor, .cm-dropCursor': { borderLeft: '2px solid var(--gold-ink)' },
  '.cm-gutters': { backgroundColor: 'var(--surface)', color: 'var(--ink-3)', border: 'none', paddingLeft: '6px' },
  '.cm-activeLine': { backgroundColor: 'color-mix(in oklab, var(--raised) 70%, transparent)' },
  '.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--ink)' },
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground': {
    backgroundColor: 'color-mix(in oklab, var(--gold) 30%, transparent)',
  },
  '.cm-selectionMatch': { backgroundColor: 'color-mix(in oklab, var(--gold) 16%, transparent)' },
  '.cm-matchingBracket, &.cm-focused .cm-matchingBracket': {
    backgroundColor: 'transparent',
    outline: '1px solid var(--gold-ink)',
    borderRadius: '2px',
  },
  '.cm-searchMatch': { backgroundColor: 'color-mix(in oklab, var(--gold) 34%, transparent)' },
  '.cm-searchMatch-selected': { backgroundColor: 'var(--gold)', color: 'var(--on-gold)' },
  '.cm-searchMatch-selected *': { color: 'var(--on-gold)' },

  // The search bar CodeMirror brings, dressed like ours.
  '.cm-panels': { backgroundColor: 'var(--surface)', color: 'var(--ink)', fontFamily: 'var(--sans)' },
  '.cm-panels.cm-panels-top': { borderBottom: '1px solid var(--line)' },
  '.cm-panel.cm-search': { padding: '10px 44px 8px 14px', fontSize: 'var(--t-13)' },
  '.cm-panel.cm-search br': { display: 'block', content: "''", marginTop: '6px' },
  '.cm-panel.cm-search label': { fontSize: 'var(--t-13)', color: 'var(--ink-2)', marginRight: '10px', whiteSpace: 'nowrap' },
  '.cm-panel.cm-search input[type=checkbox]': { accentColor: 'var(--gold)', verticalAlign: '-2px', marginRight: '5px' },
  '.cm-textfield': {
    height: '30px',
    width: 'min(100%, 220px)',
    margin: '0 8px 0 0',
    padding: '0 10px',
    border: '1px solid var(--edge)',
    borderRadius: 'var(--r-small)',
    backgroundColor: 'var(--raised)',
    fontSize: 'var(--t-13)',
  },
  '.cm-button': {
    height: '30px',
    margin: '0 6px 0 0',
    padding: '0 10px',
    border: '1px solid var(--line)',
    borderRadius: 'var(--r-small)',
    backgroundColor: 'var(--surface)',
    backgroundImage: 'none',
    fontSize: 'var(--t-13)',
    fontWeight: '600',
    textTransform: 'none',
  },
  '.cm-button:hover': { backgroundColor: 'var(--raised)' },
  '.cm-button:active': { backgroundColor: 'var(--press)', backgroundImage: 'none' },
  '.cm-panel.cm-search [name=close]': { top: '10px', right: '12px', width: '28px', height: '28px', fontSize: '20px', color: 'var(--ink-3)', cursor: 'pointer' },

  // Comparing: theirs is red, ours green, on tints that keep the text readable.
  '&.cm-merge-b .cm-changedLine, .cm-inlineChangedLine': { backgroundColor: 'color-mix(in oklab, var(--ok) 12%, transparent)' },
  '&.cm-merge-b .cm-changedText': { background: 'color-mix(in oklab, var(--ok) 26%, transparent)' },
  '.cm-deletedChunk': { position: 'relative', padding: '0 16px 0 10px', backgroundColor: 'color-mix(in oklab, var(--bad) 11%, transparent)' },
  '.cm-deletedChunk .cm-deletedText': { background: 'color-mix(in oklab, var(--bad) 24%, transparent)' },
  '&.cm-merge-b .cm-changedLineGutter': { backgroundColor: 'var(--ok)' },
  '.cm-deletedLineGutter': { backgroundColor: 'var(--bad)' },
  '.cm-deletedChunk .cm-chunkButtons': { insetInlineEnd: '10px', top: '1px', zIndex: '1' },
  '.cm-deletedChunk .cm-chunkButtons button': {
    height: '20px',
    margin: '0 0 0 4px',
    padding: '0 8px',
    border: '1px solid var(--edge)',
    borderRadius: '5px',
    backgroundColor: 'var(--surface)',
    color: 'var(--ink)',
    font: '600 var(--t-12) / 1 var(--sans)',
  },
  '.cm-deletedChunk .cm-chunkButtons button:hover': { backgroundColor: 'var(--press)' },
  '.cm-collapsedLines': { background: 'var(--raised)', color: 'var(--ink-2)', fontFamily: 'var(--sans)', padding: '4px 16px 4px 10px' },
})

const colours = HighlightStyle.define([
  { tag: [is.comment, is.meta], color: 'var(--ink-3)' },
  { tag: [is.string, is.special(is.string), is.quote], color: 'var(--ansi-green)' },
  { tag: [is.number, is.bool, is.null, is.atom], color: 'var(--ansi-magenta)' },
  { tag: [is.keyword, is.operatorKeyword, is.modifier], color: 'var(--ansi-blue)' },
  { tag: [is.propertyName, is.attributeName, is.definition(is.variableName), is.labelName], color: 'var(--ansi-cyan)' },
  { tag: [is.tagName, is.typeName, is.className, is.standard(is.variableName)], color: 'var(--ansi-yellow)' },
  { tag: is.heading, color: 'var(--ink)', fontWeight: '700' },
  { tag: is.strong, fontWeight: '700' },
  { tag: is.emphasis, fontStyle: 'italic' },
  { tag: is.link, color: 'var(--gold-ink)' },
  { tag: is.invalid, color: 'var(--bad)' },
])

export const look = [view, syntaxHighlighting(colours)]
