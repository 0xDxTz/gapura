/** CodeMirror, set up for configuration files. Loaded with the first file someone opens. */
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, indentOnInput, indentUnit } from '@codemirror/language'
import { highlightSelectionMatches, openSearchPanel, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState, type Extension, type Text } from '@codemirror/state'
import { drawSelection, EditorView, highlightActiveLine, highlightActiveLineGutter, highlightSpecialChars, keymap, lineNumbers } from '@codemirror/view'
import { t } from '$lib/i18n'
import { languageOf } from './languages'
import { look } from './look'

interface Options {
  parent: HTMLElement
  text: string
  name: string
  readOnly: boolean
  wrap: boolean
  onsave: () => void
  onchange: (dirty: boolean) => void
  oncursor: (line: number, column: number) => void
}

export class Editor {
  #view: EditorView
  #wrap = new Compartment()
  #language = new Compartment()
  #compare = new Compartment()
  #saved: Text
  /** Windows line ends are kept: some games write them and compare. */
  readonly #newline: '\r\n' | '\n'
  readonly #changed: (dirty: boolean) => void

  constructor(o: Options) {
    this.#newline = o.text.includes('\r\n') ? '\r\n' : '\n'
    this.#changed = o.onchange
    this.#view = new EditorView({
      parent: o.parent,
      state: EditorState.create({
        doc: o.text,
        extensions: [
          keymap.of([{ key: 'Mod-s', preventDefault: true, run: () => (o.onsave(), true) }]),
          lineNumbers(),
          highlightActiveLineGutter(),
          highlightSpecialChars(),
          history(),
          drawSelection(),
          indentOnInput(),
          indentUnit.of(/^\t/m.test(o.text) ? '\t' : '  '),
          bracketMatching(),
          highlightActiveLine(),
          highlightSelectionMatches(),
          search({ top: true }),
          keymap.of([...searchKeymap, ...historyKeymap, ...defaultKeymap, indentWithTab]),
          EditorState.phrases.of(phrases()),
          EditorState.readOnly.of(o.readOnly),
          EditorView.contentAttributes.of({ 'aria-label': t('files.edit.text', { name: o.name }), spellcheck: 'false' }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged) o.onchange(this.dirty)
            if (u.selectionSet || u.docChanged) {
              const { head } = u.state.selection.main
              const line = u.state.doc.lineAt(head)
              o.oncursor(line.number, head - line.from + 1)
            }
          }),
          look,
          this.#wrap.of(wrapping(o.wrap)),
          this.#language.of([]),
          this.#compare.of([]),
        ],
      }),
    })
    this.#saved = this.#view.state.doc
    void languageOf(o.name)
      ?.load()
      .then((language) => this.#set(this.#language, language))
  }

  get dirty() {
    return !this.#view.state.doc.eq(this.#saved)
  }

  /** The text as it should be written. Remember it with saved() once it is. */
  read(): { text: string; doc: Text } {
    const { doc } = this.#view.state
    return { text: doc.sliceString(0, doc.length, this.#newline), doc }
  }

  /** `doc` is on disk now; what was typed while it was being written is still unsaved. */
  saved(doc: Text) {
    this.#saved = doc
    this.#set(this.#compare, [])
    this.#changed(this.dirty)
  }

  /** Shows how the text differs from `theirs`, with a choice at every difference. */
  async compare(theirs: string) {
    const { unifiedMergeView } = await import('@codemirror/merge')
    const button = (type: 'reject' | 'accept', action: (e: MouseEvent) => void) => {
      const b = document.createElement('button')
      b.type = 'button'
      b.textContent = t(type === 'accept' ? 'files.edit.mine' : 'files.edit.theirs')
      b.onmousedown = action
      return b
    }
    this.#set(
      this.#compare,
      unifiedMergeView({ original: theirs.replaceAll('\r\n', '\n'), mergeControls: button, collapseUnchanged: { margin: 3, minSize: 8 } }),
    )
  }

  wrap(on: boolean) {
    this.#set(this.#wrap, wrapping(on))
  }
  find() {
    openSearchPanel(this.#view)
  }
  focus() {
    this.#view.focus()
  }
  destroy() {
    this.#view.destroy()
  }

  #set(part: Compartment, extension: Extension) {
    this.#view.dispatch({ effects: part.reconfigure(extension) })
  }
}

const wrapping = (on: boolean) => (on ? EditorView.lineWrapping : [])

/** CodeMirror's own words in our languages. */
const phrases = () => ({
  Find: t('files.edit.search'),
  Replace: t('files.find.replace_with'),
  next: t('files.find.next'),
  previous: t('files.find.previous'),
  all: t('files.find.all'),
  'match case': t('files.find.case'),
  'by word': t('files.find.word'),
  regexp: t('files.find.regexp'),
  replace: t('files.find.replace'),
  'replace all': t('files.find.replace_all'),
  close: t('files.find.close'),
  '$ unchanged lines': t('files.edit.same'),
})
