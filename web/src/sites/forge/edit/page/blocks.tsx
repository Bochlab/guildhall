import { Extension, mergeAttributes, Node } from "@tiptap/core"
import CodeMark from "@tiptap/extension-code"
import CodeBlock from "@tiptap/extension-code-block"
import Heading from "@tiptap/extension-heading"
import { BulletList, ListItem, OrderedList, TaskItem, TaskList } from "@tiptap/extension-list"
import { Table, TableCell, TableHeader, TableRow } from "@tiptap/extension-table"
import type { Node as PMNode } from "@tiptap/pm/model"
import { Plugin } from "@tiptap/pm/state"
import { Decoration, DecorationSet } from "@tiptap/pm/view"
import { NodeViewContent, type NodeViewProps, NodeViewWrapper, ReactNodeViewRenderer } from "@tiptap/react"
import StarterKit from "@tiptap/starter-kit"
import { createContext, lazy, Suspense, useContext, useEffect, useRef, useState } from "react"
import { colors } from "@/shared/Highlight"
import { Button } from "@/components/ui"
import { CourseMarkdown, imageUrl } from "@/shared/CourseMarkdown"
import { headingOutline } from "@/shared/headingOutline"
import { KINDS } from "./bridge"

// What a page can hold, block by block, drawn with the classes of the learner's page (.md in index.css). A new kind of block
// needs its Markdown in bridge.ts too: until then it shows as raw.

/** Where the pictures of the page come from. */
export const From = createContext({ files: "", path: "" })

type Valid = string | ((v: unknown) => void)
const only = (what: string, ok: (v: unknown) => boolean) => (v: unknown) => { if (!ok(v)) throw new RangeError("not " + what) }
// Kept for the file alone: the page does not show it, and does not read it from the HTML of another site. validate names what
// it may be, as a pasted block says so itself (clipboard.ts).
const kept = (value: unknown = null, validate: Valid = "string|null") => ({ default: value, rendered: false, parseHTML: () => value, validate })
// The first number of a list, as Markdown counts. A list of another site may say anything there, which must not cost the paste.
const counts = (n: unknown) => Number.isInteger(n) && (n as number) >= 0 && (n as number) < 1e9
const start = { default: 1, parseHTML: (e: HTMLElement) => { const n = parseInt(e.getAttribute("start") ?? "", 10); return counts(n) ? n : 1 }, validate: only("a number", counts) }
const picked = (on: boolean) => (on ? "ProseMirror-selectednode" : "")

/** The end of a line inside a paragraph, which the page shows as a space. */
const SoftBreak = Node.create({
  name: "softBreak", group: "inline", inline: true, selectable: false, marks: "_",
  parseHTML: () => [{ tag: "span[data-soft]" }], renderHTML: () => ["span", { "data-soft": "" }, " "], renderText: () => " ",
})

const Alert = Node.create({
  name: "alert", group: "block", content: "block+", defining: true, addAttributes: () => ({ kind: kept("TIP", only("a kind of box", (k) => typeof k === "string" && KINDS.includes(k.toUpperCase()))) }),
  parseHTML: () => [{ tag: "div[data-alert]" }], renderHTML: ({ HTMLAttributes }) => ["div", mergeAttributes(HTMLAttributes, { "data-alert": "" }), 0],
  addNodeView: () => ReactNodeViewRenderer(({ node, updateAttributes }: NodeViewProps) => {
    const kind = (node.attrs.kind as string).toUpperCase()
    return (
      <NodeViewWrapper className={"callout " + kind.toLowerCase()}>
        <select contentEditable={false} aria-label="Kind of box" className="page-kind" value={kind} onChange={(e) => updateAttributes({ kind: e.target.value })}>{KINDS.map((k) => <option key={k} value={k}>{k[0] + k.slice(1).toLowerCase()}</option>)}</select>
        <NodeViewContent className="in" />
      </NodeViewWrapper>
    )
  }),
})

const PRESSED = "button, input, textarea, select, .map"
/** ProseMirror makes a chosen block one to drag, and the browser would drag it, or the words chosen around it, instead of
 * drawing a line. So from a press on what is there to press until it is let go, nothing is dragged. */
const press = (e: React.PointerEvent) => {
  if (!(e.target as Element).closest(PRESSED)) return
  e.currentTarget.closest("[draggable=true]")?.removeAttribute("draggable")
  const up = new AbortController(), now = { capture: true, signal: up.signal }
  addEventListener("dragstart", (d) => { d.preventDefault(); d.stopPropagation() }, now)
  for (const end of ["pointerup", "pointercancel"]) addEventListener(end, () => up.abort(), now)
}
const DiagramEdit = lazy(() => import("./DiagramEdit"))

/** A block that is written as text, or a drawn one by hand, and shown as the learner sees it. */
const asText = (name: string, label: string, markdown: (source: string) => string, drawn?: boolean) => Node.create({
  name, group: "block", atom: true, addAttributes: () => ({ source: kept("", "string") }), parseHTML: () => [], renderHTML: () => ["div", { "data-source": name }],
  addNodeView: () => ReactNodeViewRenderer(({ node, updateAttributes, selected }: NodeViewProps) => {
    const [open, setOpen] = useState(false), [byHand, setByHand] = useState(!!drawn), field = useRef<HTMLTextAreaElement>(null), from = useContext(From), source = node.attrs.source as string
    useEffect(() => { if (open) field.current?.focus() }, [open, byHand])
    return (
      <NodeViewWrapper className={picked(selected)}>
        <div contentEditable={false} onPointerDownCapture={press}>
          <div className="mb-1 flex items-center justify-between gap-2 text-small text-muted">{label}<span className="flex-1" />{drawn && open && <Button type="button" variant="plain" size="sm" onClick={() => setByHand(!byHand)}>{byHand ? "As text" : "Draw it"}</Button>}<Button type="button" variant={open ? "normal" : "edit"} size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Done" : "Edit"}<span className="sr-only"> {label.toLowerCase()}</span></Button></div>
          {open && byHand && <Suspense fallback={<p className="p-3">Loading...</p>}><DiagramEdit source={source} set={(source) => updateAttributes({ source })} /></Suspense>}
          {open && !byHand && <textarea ref={field} aria-label={label + " as text"} rows={Math.min(14, source.split("\n").length + 1)} className="input mb-2 h-auto font-mono text-small" value={source} onChange={(e) => updateAttributes({ source: e.target.value })} />}
          {!(open && byHand) && <CourseMarkdown courseId={0} {...from} text={markdown(source)} />}
        </div>
      </NodeViewWrapper>
    )
    // A press on what is there to press, or in the drawing, is not for the page: it would select the block and draw it anew.
  }, { stopEvent: ({ event }) => !/^(drag|drop)/.test(event.type) && !!(event.target as Element).closest?.(PRESSED) }),
})

const Picture = Node.create({
  name: "image", group: "inline", inline: true, atom: true, draggable: true, addAttributes: () => ({ src: kept("", "string"), alt: kept("", "string"), title: kept() }),
  parseHTML: () => [], renderHTML: ({ node }) => ["img", { alt: node.attrs.alt as string }],
  addNodeView: () => ReactNodeViewRenderer(({ node, updateAttributes, selected }: NodeViewProps) => {
    const { files, path } = useContext(From), alt = node.attrs.alt as string
    return (
      <NodeViewWrapper as="span" className="block">
        <img src={imageUrl(files, path, node.attrs.src as string) || undefined} alt={alt} className={picked(selected)} />
        <label className="mt-1.5 flex items-center gap-2 text-small text-muted" contentEditable={false}><span className="flex-none">It shows</span><input className="input" aria-label="What the picture shows" value={alt} maxLength={200} onChange={(e) => updateAttributes({ alt: e.target.value })} /></label>
      </NodeViewWrapper>
    )
  }, { as: "span" }),
})

const LANGUAGES = ["", "console", "bash", "powershell", "python", "json", "yaml"]
const PROMPT = /^\$ /m
/** The colors of a block, kept while it is the same: every key asks for those of the whole page. */
const known = new WeakMap<PMNode, ReturnType<typeof colors>>()
const colored = (n: PMNode, language: string) => { let c = known.get(n); if (!c) known.set(n, c = colors(n.textContent, language)); return c }
const Code = CodeBlock.extend({
  addAttributes: () => ({ language: kept(), meta: kept() }),
  addNodeView: () => ReactNodeViewRenderer(({ node, updateAttributes }: NodeViewProps) => {
    const language = (node.attrs.language as string | null) ?? ""
    return (
      <NodeViewWrapper className="example">
        <div className="border-b px-3 py-1.5" contentEditable={false}>
          <select aria-label="Kind of code" className="h-6 bg-window-bar font-mono text-small text-accent uppercase" value={language} onChange={(e) => updateAttributes({ language: e.target.value || null })}>{[...new Set([...LANGUAGES, language])].map((l) => <option key={l} value={l}>{l || "text"}</option>)}</select>
        </div>
        <pre><NodeViewContent<"code"> as="code" /></pre>
      </NodeViewWrapper>
    )
  }),
  // Code has its colors and the commands of a session stand out, as they do for the learner.
  addProseMirrorPlugins: () => [new Plugin({ props: { decorations: ({ doc }) => {
    const all: Decoration[] = []
    doc.descendants((n, pos) => {
      if (n.type.name !== "codeBlock") return
      const language = (n.attrs.language as string | null) ?? ""
      if (!/^(console|shell-session)$/.test(language)) {
        for (const c of colored(n, language)) all.push(Decoration.inline(pos + 1 + c.from, pos + 1 + c.to, { class: c.class }))
        return false
      }
      const prompt = PROMPT.test(n.textContent) ? "$ " : "# "
      let at = pos + 1
      for (const line of n.textContent.split("\n")) {
        if (line.startsWith(prompt)) all.push(Decoration.inline(at, at + 2, { class: "prompt" }), Decoration.inline(at + 2, at + line.length, { class: "command" }))
        at += line.length + 1
      }
      return false
    })
    return DecorationSet.create(doc, all)
  } } })],
})

// These tags determine the editor's heading sizes and the HTML sent to the clipboard.
const UNDER = ["h4", "h5", "h6", "h6", "h6", "h6"]
const Headings = Heading.extend({
  addAttributes: () => ({ level: { default: 1, rendered: false, validate: only("a heading", (n) => typeof n === "number" && !!UNDER[n - 1]) } }),
  parseHTML: () => [{ tag: "[data-level]", getAttrs: (e: HTMLElement) => ({ level: UNDER[Number(e.dataset.level) - 1] ? Number(e.dataset.level) : 1 }) }, ...[1, 2, 3, 4, 5, 6].map((level) => ({ tag: "h" + level, attrs: { level } }))],
  renderHTML: ({ node }) => [UNDER[(node.attrs.level as number) - 1], { "data-level": node.attrs.level as number }, 0],
  addProseMirrorPlugins: () => [new Plugin({ props: { decorations({ doc }) {
    // The editor panel's h2 sets the starting level. Decorations apply only to the live editor.
    const levelFor = headingOutline(3)
    const headings: Decoration[] = []
    doc.descendants((node, pos) => {
      if (node.type.name === "heading") {
        headings.push(Decoration.node(pos, pos + node.nodeSize, { "aria-level": String(levelFor(node.attrs.level)) }))
      }
      return !node.isTextblock
    })
    return DecorationSet.create(doc, headings)
  } } })],
})

const Tables = Table.extend({
  renderHTML: () => ["div", { class: "table-scroll", role: "region", "aria-label": "Scrollable table", tabindex: "0" }, ["table", ["tbody", 0]]],
}).configure({ resizable: false, View: null })

// A table of Markdown has no cell over two columns or rows, wherever it was copied from.
const one = { default: 1, rendered: false, parseHTML: () => 1, validate: only("one", (n) => n === 1) }
const cell = { content: "paragraph", addAttributes(this: { parent: (() => object) | undefined }) { return { ...this.parent?.(), colspan: one, rowspan: one, colwidth: { default: null, rendered: false, parseHTML: () => null, validate: "null" } } } }
const loose = { loose: kept(false, "boolean") }, item = { spread: kept(false, "boolean"), gap: kept(null, "boolean|null") }
const Numbered = OrderedList.extend({
  addAttributes() { return { ...this.parent?.(), start, ...loose } },
  // Typing "1. " starts a list, and a number above what a list can start with stays as typed.
  addInputRules() { return (this.parent?.() ?? []).map((rule) => Object.assign(rule, { find: /^(\d{1,9})\.\s$/ })) },
})
/** Every block and mark that a page can hold. */
export const blocks = [
  StarterKit.configure({
    code: false, codeBlock: false, heading: false, bulletList: false, orderedList: false, listItem: false, underline: false, trailingNode: false, dropcursor: { color: "var(--accent)", width: 2 },
    // Only a whole address becomes a link by itself: run.sh is a file, and not a site in Saint Helena.
    link: { openOnClick: false, defaultProtocol: "https", shouldAutoLink: (url) => /^https?:\/\//.test(url) },
  }),
  BulletList.extend({ addAttributes: () => loose }), Numbered, TaskList.extend({ addAttributes: () => loose }),
  ListItem.extend({ addAttributes: () => item }), TaskItem.extend({ addAttributes() { return { ...this.parent?.(), checked: { ...(this.parent?.() as { checked: object }).checked, validate: "boolean" }, ...item } } }).configure({ nested: true }),
  Tables, TableRow, TableCell.extend(cell), TableHeader.extend(cell),
  Headings, CodeMark.extend({ excludes: "" }), SoftBreak, Alert, Picture, Code,
  asText("diagram", "Diagram", (s) => "```diagram\n" + s + "\n```", true), asText("raw", "Markdown", (s) => s),
  Extension.create({ name: "leave", addKeyboardShortcuts() { return { Escape: () => this.editor.commands.blur() } } }), // Tab moves on in a list and a table
]
