import { autocompletion, type CompletionContext, completionKeymap, type CompletionResult } from "@codemirror/autocomplete"
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands"
import { yaml } from "@codemirror/lang-yaml"
import { foldGutter, foldKeymap, HighlightStyle, syntaxHighlighting } from "@codemirror/language"
import { type Diagnostic, forceLinting, linter, lintGutter, lintKeymap } from "@codemirror/lint"
import { search, searchKeymap } from "@codemirror/search"
import { Annotation, EditorState, type Extension, RangeSet, StateEffect, StateField } from "@codemirror/state"
import { Decoration, EditorView, GutterMarker, gutterLineClass, highlightActiveLine, keymap, lineNumbers } from "@codemirror/view"
import { tags as t } from "@lezer/highlight"
import { useEffect, useRef } from "react"
import { isMap, isScalar, isSeq, parseDocument, type Scalar } from "yaml"
import type { CodeProps, RangeText } from "./code"
import { around, keysAt, mistakes, nearest, valuesAt } from "./schema"

const v = (n: string) => `var(--${n})`
const look = EditorView.theme({
  "&": { color: v("ink"), backgroundColor: v("control"), border: `1px solid ${v("border")}`, borderRadius: "6px", fontSize: "0.84375rem", height: "100%", overflow: "hidden" },
  "&.cm-focused": { outline: "none" }, "&:focus-within": { outline: `2px solid ${v("accent")}`, outlineOffset: "1px" },
  ".cm-scroller": { fontFamily: "var(--font-mono)", lineHeight: "1.5", fontVariantLigatures: "none", scrollbarColor: `${v("border")} transparent` },
  ".cm-gutters": { backgroundColor: v("control"), color: v("muted"), borderRight: `1px solid ${v("border")}` },
  ".cm-content": { caretColor: v("ink") },
  ".cm-activeLine": { backgroundColor: "color-mix(in srgb, var(--active) 45%, transparent)" },
  ".cm-open": { backgroundColor: "color-mix(in srgb, var(--accent) 14%, transparent)", boxShadow: "inset 3px 0 0 var(--accent)" },
  ".cm-remark": { color: v("gold"), fontWeight: "700" },
  ".cm-selectionMatch": { backgroundColor: v("active") },
  ".cm-foldGutter": { width: "1rem" }, ".cm-foldPlaceholder": { backgroundColor: v("active"), border: "0", color: v("ink"), padding: "0 0.4rem" },
  ".cm-tooltip": { backgroundColor: v("window"), border: `1px solid ${v("window-line")}`, borderRadius: "5px", color: v("ink"), boxShadow: v("glow"), overflow: "hidden", maxWidth: "min(34rem, 88vw)" },
  ".cm-tooltip-autocomplete > ul": { fontFamily: "var(--font-mono)", maxHeight: "15rem" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li": { padding: "0.3rem 0.6rem", lineHeight: "1.4" },
  ".cm-tooltip.cm-tooltip-autocomplete > ul > li[aria-selected]": { backgroundColor: v("active"), color: v("ink") },
  ".cm-completionDetail": { fontStyle: "normal", fontFamily: "var(--font-sans)", color: v("muted"), marginLeft: "0.75rem" }, ".cm-completionMatchedText": { textDecoration: "none", color: v("accent") },
  ".cm-diagnostic": { fontFamily: "var(--font-sans)", padding: "0.5rem 0.75rem" }, ".cm-diagnostic-error": { borderLeft: `4px solid ${v("danger")}` }, ".cm-diagnostic-warning": { borderLeft: `4px solid ${v("gold")}` },
  ".cm-diagnosticAction": { backgroundColor: v("active"), color: v("ink"), border: `1px solid ${v("border")}`, borderRadius: "4px", padding: "0.15rem 0.6rem" },
  ".cm-panels": { backgroundColor: v("window-bar"), color: v("ink") },
  ".cm-panel.cm-search input, .cm-panel.cm-search button": { background: v("control"), color: v("ink"), border: `1px solid ${v("border")}`, borderRadius: "4px" },
}, { dark: true })
const colors = HighlightStyle.define([
  { tag: [t.definition(t.propertyName), t.propertyName], color: v("blue") }, { tag: [t.string, t.content], color: v("green") }, { tag: t.comment, color: v("muted") }, { tag: [t.number, t.bool, t.null], color: v("gold") },
])

/** The mistakes in a YAML text, and in a range config those that Ludus would not take. */
function check(text: string, range?: RangeText): Diagnostic[] {
  const doc = parseDocument(text)
  if (doc.errors.length) {
    return doc.errors.map((e) => {
      const from = Math.min(e.pos[0], Math.max(0, text.length - 1))
      return { from, to: Math.min(Math.max(e.pos[1], from + 1), text.length), severity: "error", message: e.message.split("\n")[0].replace(/ at line \d+.*/, "") }
    })
  }
  if (!range) return []
  const swap = (word: string) => [{ name: `Change it to ${word}`, apply: (w: EditorView, from: number, to: number) => w.dispatch({ changes: { from, to, insert: word } }) }]
  const out: Diagnostic[] = (range.schema ? mistakes(doc, range.schema) : []).map((m) => ({ from: m.from, to: m.to, severity: "error", message: m.says, actions: m.meant ? swap(m.meant) : [] }))
  // What no schema can say: which templates there are, and that an address is one VM's.
  const names = range.templates.map((x) => x.word), taken = new Map<string, string>(), vms = doc.get("ludus")
  if (isSeq(vms)) for (const vm of vms.items) if (isMap(vm)) {
    const template = vm.get("template", true), ip = vm.get("ip_last_octet", true)
    if (isScalar(template) && template.range && template.value && names.length && !names.includes(String(template.value))) {
      const meant = nearest(String(template.value), names)
      out.push({ from: template.range[0], to: template.range[1], severity: "error", message: "Ludus has no such template.", actions: meant ? swap(meant) : [] })
    }
    const at = `${vm.get("vlan")}.${vm.get("ip_last_octet")}`, other = taken.get(at)
    if (other !== undefined && isScalar(ip) && (ip as Scalar).range) out.push({ from: ip.range![0], to: ip.range![1], severity: "error", message: `${other || "Another VM"} has this address already.` })
    else taken.set(at, String(vm.get("vm_name") ?? "").replace(/^\{\{\s*range_id\s*\}\}-/, ""))
  }
  return out
}

function complete(c: CompletionContext, range?: RangeText): CompletionResult | null {
  if (!range?.schema) return null
  const line = c.state.doc.lineAt(c.pos), before = line.text.slice(0, c.pos - line.from)
  const m = /^( *)((?:- +)?)([\w-]*)(: +(\S*))?$/.exec(before)
  if (!m) return null
  const [, pad, dash, key, value, typed] = m
  const lines = c.state.doc.toString().split("\n"), column = pad.length + dash.length
  const path = around(lines, line.number - 1, column, !!dash)
  const offers = value === undefined ? keysAt(range.schema, path) : key === "template" ? range.templates : valuesAt(range.schema, [...path, key])
  const from = c.pos - (value === undefined ? key : typed).length
  if (!offers.length || value === undefined && !key && !c.explicit) return null
  return { from, validFor: /^\S*$/, options: offers.map((o) => ({ label: o.word, detail: o.says && o.says.length > 60 ? o.says.slice(0, 58) + "..." : o.says, apply: value === undefined ? o.word + ": " : o.word, type: "text" })) }
}

const open = StateEffect.define<[number, number] | undefined>()
const openLines = StateField.define({
  create: () => Decoration.none,
  update(d, tr) {
    d = d.map(tr.changes)
    for (const e of tr.effects) if (e.is(open)) d = !e.value ? Decoration.none : Decoration.set(Array.from({ length: e.value[1] - e.value[0] + 1 }, (_, i) => Decoration.line({ class: "cm-open" }).range(tr.state.doc.line(e.value![0] + i).from)))
    return d
  },
  provide: (f) => EditorView.decorations.from(f),
})
const remark = new class extends GutterMarker { elementClass = "cm-remark" }()
const remarks = StateEffect.define<number[]>()
const remarkLines = StateField.define<RangeSet<GutterMarker>>({
  create: () => RangeSet.empty,
  update(d, tr) {
    d = d.map(tr.changes)
    for (const e of tr.effects) if (e.is(remarks)) d = RangeSet.of(e.value.filter((n) => n > 0 && n <= tr.state.doc.lines) /* a line that changed since has no place */.map((n) => remark.range(tr.state.doc.line(n).from)), true)
    return d
  },
  provide: (f) => gutterLineClass.from(f),
})
/** Marks a change that came from outside, which the caller knows already. */
const outside = Annotation.define<boolean>()

/** The text of a file. value stays the only state: a change from a form or the map comes in as the smallest edit, so that
 * the place in the text stays, and Ctrl+Z takes it back as well. */
export default function CodeMirror({ label, value, set, line, show, marks, range, wrap }: CodeProps) {
  const box = useRef<HTMLDivElement>(null), view = useRef<EditorView>(null)
  const now = useRef({ set, range })
  now.current = { set, range }
  useEffect(() => {
    const isYaml = /\.ya?ml$/i.test(label)
    const more: Extension = isYaml ? [yaml(), foldGutter(), lintGutter(), linter((w) => check(w.state.doc.toString(), now.current.range), { delay: 250 }), autocompletion({ override: [(c) => complete(c, now.current.range)], icons: false })] : []
    const w = new EditorView({ parent: box.current!, state: EditorState.create({ doc: value, extensions: [
      lineNumbers(), history(), highlightActiveLine(), wrap ? EditorView.lineWrapping : [], more, look, syntaxHighlighting(colors), openLines, remarkLines, search({ top: true }),
      keymap.of([...(isYaml ? [...completionKeymap, ...lintKeymap, ...foldKeymap] : []), ...searchKeymap, ...historyKeymap, ...defaultKeymap]), // Tab leaves it
      EditorState.readOnly.of(!now.current.set), EditorView.contentAttributes.of({ "aria-label": label, tabindex: "0", ...(now.current.set ? {} : { "aria-readonly": "true" }) }),
      EditorView.updateListener.of((u) => { if (u.docChanged && !u.transactions.some((x) => x.annotation(outside))) now.current.set?.(u.state.doc.toString()) }),
    ] }) })
    view.current = w
    return () => w.destroy()
    // The text is only where it begins: the effect below brings in each later one.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [label, !set])
  useEffect(() => {
    const w = view.current!, was = w.state.doc.toString()
    if (was === value) return
    let a = 0, b = 0
    while (a < was.length && was[a] === value[a]) a++
    while (b < was.length - a && b < value.length - a && was[was.length - 1 - b] === value[value.length - 1 - b]) b++
    w.dispatch({ changes: { from: a, to: was.length - b, insert: value.slice(a, value.length - b) }, annotations: outside.of(true) })
  }, [value])
  useEffect(() => { if (range) forceLinting(view.current!) }, [range])
  useEffect(() => { view.current!.dispatch({ effects: remarks.of(marks ?? []) }) }, [marks?.join()]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    const w = view.current!
    if (!line) return
    const at = w.state.doc.line(Math.min(line, w.state.doc.lines))
    w.dispatch({ selection: { anchor: at.from, head: at.to }, effects: EditorView.scrollIntoView(at.from, { y: "center" }) })
    w.focus()
  }, [line, label])
  const [from, to] = show?.lines ?? [0, 0], spot = show?.spot
  useEffect(() => {
    const w = view.current!, end = w.state.doc.lines
    w.dispatch({ effects: open.of(from && from <= end ? [from, Math.min(to, end)] : undefined) })
  }, [from, to])
  useEffect(() => {
    const w = view.current!
    if (from && from <= w.state.doc.lines && !w.hasFocus) w.dispatch({ effects: EditorView.scrollIntoView(w.state.doc.line(from).from, { y: "start", yMargin: 60 }) })
    // Only when it is another place: the lines of the same one move while the text above them changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [spot])
  return <div ref={box} className="h-full min-h-0" />
}
