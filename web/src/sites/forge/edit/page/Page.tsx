import { Editor, Extension } from "@tiptap/core"
import { Slice } from "@tiptap/pm/model"
import { NodeSelection, TextSelection } from "@tiptap/pm/state"
import { EditorContent, ReactRenderer, useEditorState } from "@tiptap/react"
import { BubbleMenu } from "@tiptap/react/menus"
import Suggestion, { type SuggestionProps } from "@tiptap/suggestion"
import { ArrowDown, ArrowUp, Bold, Code, CodeXml, GripVertical, Heading2, Heading3, ImagePlus, Italic, Lightbulb, Link, List, ListChecks, ListOrdered, type LucideIcon, Minus, Network, Pilcrow, Plus, Quote, Redo2, Strikethrough, Table, Terminal, Undo2 } from "lucide-react"
import { useEffect, useMemo, useRef, useState } from "react"
import { Button } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { SAMPLE } from "@/shared/diagramLayout"
import { FormField } from "@/shared/Form"
import { useImages } from "../upload"
import type { Work } from "../work"
import { blocks, From } from "./blocks"
import { open, type Page as Read, save } from "./bridge"
import { clipboard, pictures } from "./clipboard"

// The editor of a page, which looks as the page does for a learner. It is Tiptap; what it holds is in blocks.tsx, and how
// that becomes the lines of the file in bridge.ts.

type Do = (e: Editor) => unknown
type Command = { name: string; Icon: LucideIcon; /** in the menu of / */ says?: string; /** in the bar, with whether the cursor is in one */ on?: (e: Editor) => boolean; run: Do }
const c = (e: Editor) => e.chain().focus()
const type = (text: string) => ({ type: "text", text })

const mark = (name: string, Icon: LucideIcon, m: string): Command => ({ name, Icon, on: (e) => e.isActive(m), run: (e) => c(e).toggleMark(m).run() })
const MARKS = [mark("Bold", Bold, "bold"), mark("Italic", Italic, "italic"), mark("Code in a line", Code, "code")]
/** What a press does to the words that are selected, right above them. */
const OVER = [...MARKS, mark("Strike through", Strikethrough, "strike")]
/** What the menu puts on the page. The picture and the link ask something first, so the page adds how. */
const BLOCKS: Command[] = [
  { name: "Text", Icon: Pilcrow, says: "An ordinary paragraph", run: (e) => c(e).setParagraph().run() },
  { name: "Heading", Icon: Heading2, says: "Begins a part of the page", on: (e) => e.isActive("heading", { level: 2 }), run: (e) => c(e).toggleHeading({ level: 2 }).run() },
  { name: "Small heading", Icon: Heading3, says: "Inside a part", on: (e) => e.isActive("heading", { level: 3 }), run: (e) => c(e).toggleHeading({ level: 3 }).run() },
  { name: "List", Icon: List, says: "Points in any order", on: (e) => e.isActive("bulletList"), run: (e) => c(e).toggleBulletList().run() },
  { name: "Numbered list", Icon: ListOrdered, says: "Steps in order", on: (e) => e.isActive("orderedList"), run: (e) => c(e).toggleOrderedList().run() },
  { name: "To-do list", Icon: ListChecks, says: "Boxes as a reminder", on: (e) => e.isActive("taskList"), run: (e) => c(e).toggleTaskList().run() },
  { name: "Tip or warning", Icon: Lightbulb, says: "A box that stands out", on: (e) => e.isActive("alert"), run: (e) => (e.isActive("alert") ? c(e).lift("alert") : c(e).wrapIn("alert")).run() },
  { name: "Commands", Icon: Terminal, says: "What to type and what it prints", on: (e) => e.isActive("codeBlock"), run: (e) => (e.isActive("codeBlock") ? c(e).setParagraph() : c(e).insertContent({ type: "codeBlock", attrs: { language: "console" }, content: [type("$ whoami")] })).run() },
  { name: "Code", Icon: CodeXml, says: "A script or a file, in color", run: (e) => c(e).insertContent({ type: "codeBlock", attrs: { language: "bash" } }).run() },
  { name: "Diagram", Icon: Network, says: "Boxes and arrows, from text", run: (e) => c(e).insertContent({ type: "diagram", attrs: { source: `alt: ${SAMPLE}\nOne -> Two: how` } }).run() },
  { name: "Table", Icon: Table, says: "Rows and columns", run: (e) => c(e).insertTable({ rows: 3, cols: 2, withHeaderRow: true }).run() },
  { name: "Quote", Icon: Quote, says: "Someone else's words", run: (e) => c(e).toggleBlockquote().run() },
  { name: "Line", Icon: Minus, says: "Across the page", run: (e) => c(e).setHorizontalRule().run() },
]
const IN_TABLE: [string, Do][] = [["Add a row", (e) => c(e).addRowAfter().run()], ["Add a column", (e) => c(e).addColumnAfter().run()], ["Remove the row", (e) => c(e).deleteRow().run()], ["Remove the column", (e) => c(e).deleteColumn().run()], ["Remove the table", (e) => c(e).deleteTable().run()]]

/** Moves the block with the cursor past the one above or below it. */
function move(e: Editor, by: -1 | 1) {
  const { doc, selection, tr } = e.state, i = selection.$from.index(0), j = i + by
  if (j < 0 || j >= doc.childCount) return true
  const from = selection.$from.depth ? selection.$from.before(1) : selection.from, block = doc.child(i), other = doc.child(j)
  const to = by < 0 ? from - other.nodeSize : from + other.nodeSize
  tr.delete(from, from + block.nodeSize).insert(to, block)
  tr.setSelection(selection instanceof NodeSelection && !selection.$from.depth ? NodeSelection.create(tr.doc, to) : TextSelection.near(tr.doc.resolve(to + selection.from - from)))
  e.view.dispatch(tr.scrollIntoView())
  return true
}

const Menu = ({ items, at, pick }: { items: Command[]; at: number; pick: (b: Command) => void }) => (
  <div className="page-menu" role="listbox" id="page-menu" aria-label="Insert" tabIndex={-1}>
    {items.map((b, i) => (
      <div key={b.name} id={"page-menu-" + i} role="option" aria-selected={i === at} ref={(e) => { if (i === at) e?.scrollIntoView({ block: "nearest" }) }} onMouseDown={(e) => { e.preventDefault(); pick(b) }}>
        <b.Icon aria-hidden /><span>{b.name}<small>{b.says}</small></span>
      </div>
    ))}
    {!items.length && <p className="px-2 py-1.5 text-small text-muted">Nothing has that name.</p>}
  </div>
)

/** The menu that / opens at the start of a line. */
const slash = (all: () => Command[]) => Extension.create({
  name: "slash",
  addProseMirrorPlugins() {
    return [Suggestion<Command>({
      editor: this.editor, char: "/", startOfLine: true, container: "main",
      items: ({ query }) => all().filter((b) => (b.name + " " + b.says).toLowerCase().includes(query.toLowerCase())),
      command: ({ editor, range, props }) => { editor.chain().focus().deleteRange(range).run(); props.run(editor) },
      render: () => {
        let menu: ReactRenderer | undefined, off = () => {}, at = 0, now: SuggestionProps<Command>
        const show = () => {
          menu?.updateProps({ items: now.items, at, pick: now.command })
          now.editor.view.dom.setAttribute("aria-activedescendant", "page-menu-" + at)
        }
        return {
          onStart: (p) => { now = p; at = 0; menu = new ReactRenderer(Menu, { editor: p.editor, props: { items: p.items, at, pick: p.command } }); off = p.mount(menu.element); p.editor.view.dom.setAttribute("aria-controls", "page-menu"); show() },
          onUpdate: (p) => { now = p; at = 0; show() },
          onKeyDown: ({ event: e }) => {
            const n = now.items.length
            if (n && (e.key === "ArrowDown" || e.key === "ArrowUp")) { at = (at + (e.key === "ArrowDown" ? 1 : n - 1)) % n; show(); return true }
            if (n && e.key === "Enter") { now.command(now.items[at]); return true }
            return false
          },
          onExit: () => { off(); menu?.destroy(); for (const a of ["aria-activedescendant", "aria-controls"]) now.editor.view.dom.removeAttribute(a) },
        }
      },
    })]
  },
})

const HINT = "Write, or type / for a heading, a list, a picture..."

export default function Page({ w, label, text, set, files, folder, from, path }: {
  w: Work; label: string; text: string; set: (text: string) => void
  /** where the browser gets the files of the Course */ files: string; /** the folder for new pictures, */ folder: string; /** and the way there from the page */ from: string; path: string
}) {
  const [editor, setEditor] = useState<Editor | null>(null), [link, setLink] = useState<{ href: string; text?: string } | null>(null)
  const read = useRef<Read>(null), last = useRef(text)
  const images = useImages({ w, folder, from, onDone: (all) => { if (editor) c(editor).insertContent(all.map((attrs) => ({ type: "paragraph", content: [{ type: "image", attrs }] }))).run() } })
  const now = useRef({ set, images })
  now.current = { set, images }
  const all = useMemo((): Command[] => [...BLOCKS.slice(0, -2), { name: "Picture", Icon: ImagePlus, says: "From your computer", run: () => now.current.images.ask() }, ...BLOCKS.slice(-2)], [])
  const askLink = (e: Editor) => { if (e.isActive("link")) c(e).extendMarkRange("link").run(); setLink({ href: (e.getAttributes("link").href as string | undefined) ?? "", text: e.state.selection.empty ? "" : undefined }) }

  useEffect(() => {
    const e = new Editor({
      extensions: [...blocks, slash(() => all), Extension.create({ name: "keys", addKeyboardShortcuts() { return { "Alt-ArrowUp": () => move(this.editor, -1), "Alt-ArrowDown": () => move(this.editor, 1), "Mod-k": () => { askLink(this.editor); return true } } } })],
      editorProps: {
        ...clipboard(),
        attributes: { class: "md", role: "textbox", "aria-multiline": "true", "aria-label": label, "aria-describedby": "page-help", style: `--hint: "${HINT}"` },
        clipboardTextParser: (t, _, __, view) => Slice.maxOpen(open(t, view.state.schema).doc.content), // pasted text is Markdown
        handlePaste: (_, ev) => { const p = pictures(ev.clipboardData); if (p.length) now.current.images.take(p); return p.length > 0 },
        handleDrop: (view, ev) => {
          const p = pictures(ev.dataTransfer), at = view.posAtCoords({ left: ev.clientX, top: ev.clientY })
          if (!p.length) return false
          if (at) view.dispatch(view.state.tr.setSelection(TextSelection.near(view.state.doc.resolve(at.pos))))
          now.current.images.take(p)
          return true
        },
      },
      onUpdate: ({ editor }) => { last.current = save(editor.state.doc, read.current!); now.current.set(last.current) },
    })
    setEditor(e)
    return () => e.destroy()
  }, [label, all])
  // The text of the file is what counts: one that came from elsewhere is read again.
  useEffect(() => {
    if (!editor || read.current && text === last.current) return
    const first = !read.current
    last.current = text
    read.current = open(text, editor.schema)
    const { tr } = editor.state
    tr.replaceWith(0, tr.doc.content.size, read.current.doc.content).setMeta("preventUpdate", true)
    if (first) tr.setMeta("addToHistory", false).setSelection(TextSelection.atStart(tr.doc))
    editor.view.dispatch(tr)
  }, [editor, text])
  useEffect(() => () => { read.current = null }, [editor])

  return (
    <From.Provider value={useMemo(() => ({ files, path }), [files, path])}>
      {editor && <Bar editor={editor} all={all} link={askLink} />}
      {images.view}
      <p id="page-help" className="sr-only">Type / at the start of a line to insert a block. Alt with an arrow up or down moves a block. Escape leaves the text.</p>
      <div className="page-text">
        {editor && <Grip editor={editor} />}
        {editor && <Over editor={editor} link={askLink} />}
        <EditorContent editor={editor} />
      </div>
      {link && editor && (
        <FormWindow title="Link" line={link.href ? "Without an address the link goes away and its text stays." : "A web address opens in a new tab. # and the key of a unit, such as #first-lab, leads to that unit of the Course."} action="Done" onCancel={() => setLink(null)} onSubmit={(v) => {
          const typed = v.href.trim(), port = /^(?!(tel|sms):)[^:/?#]+:\d{1,5}($|[/?#])/i, href = !typed || !port.test(typed) && /^([a-z][a-z0-9+.-]*:|#)/i.test(typed) ? typed : "https://" + typed
          setLink(null)
          if (!href) c(editor).unsetLink().run()
          else if (link.text === undefined) c(editor).setLink({ href }).run()
          else c(editor).insertContent({ ...type(v.text.trim() || href), marks: [{ type: "link", attrs: { href } }] }).run()
        }}>
          {link.text !== undefined && <FormField name="text" label="Text" autoComplete="off" />}
          <FormField name="href" label="Address" defaultValue={link.href} autoComplete="off" placeholder="https:// or #unit" required={!link.href} />
        </FormWindow>
      )}
    </From.Provider>
  )
}

/** The buttons above the page: one row, on a phone with what else there is in one menu. */
function Bar({ editor, all, link }: { editor: Editor; all: Command[]; link: Do }) {
  const is = useEditorState({ editor, selector: ({ editor: e }) => ({
    ...Object.fromEntries([...MARKS, ...all].map((b) => [b.name, !!b.on?.(e)])), Link: e.isActive("link"), table: e.isActive("table"), undo: e.can().undo(), redo: e.can().redo(),
  }) as Record<string, boolean> })
  const one = ({ name, Icon, run, on }: Omit<Command, "says">, className = "", off = false) => (
    <Button key={name} type="button" variant="plain" size="icon-sm" className={className} aria-label={name} title={name} aria-pressed={on && is[name]} disabled={off} onMouseDown={(e) => e.preventDefault()} onClick={() => run(editor)}><Icon aria-hidden /></Button>
  )
  const wide = "@max-[560px]:hidden"
  return (
    <div role="group" aria-label="Formatting" className="page-bar">
      <label className="btn plain icon sm relative @min-[560px]:hidden" title="Insert"><Plus aria-hidden />
        <select aria-label="Insert" className="absolute inset-0 cursor-pointer opacity-0" value="" onChange={(e) => all.find((b) => b.name === e.target.value)?.run(editor)}><option value="" disabled>Insert</option>{all.map((b) => <option key={b.name}>{b.name}</option>)}</select>
      </label>
      {all.slice(1, 3).map((b) => one(b, wide))}
      <span className={"sep " + wide} />
      {MARKS.map((b) => one(b))}
      {one({ name: "Link", Icon: Link, on: () => true, run: link })}
      <span className={"sep " + wide} />
      {all.slice(3, -2).filter((b) => b.name !== "Code").map((b) => one(b, wide))}
      <span className="flex-1" />
      {one({ name: "Move this block up", Icon: ArrowUp, run: (e) => { move(e, -1); e.view.focus() } })}
      {one({ name: "Move this block down", Icon: ArrowDown, run: (e) => { move(e, 1); e.view.focus() } })}
      {one({ name: "Undo", Icon: Undo2, run: (e) => c(e).undo().run() }, "", !is.undo)}
      {one({ name: "Redo", Icon: Redo2, run: (e) => c(e).redo().run() }, "", !is.redo)}
      {is.table && <div role="group" aria-label="Table" className="flex basis-full flex-wrap gap-1 pb-0.5">{IN_TABLE.map(([name, run]) => <Button key={name} type="button" variant="normal" size="sm" onMouseDown={(e) => e.preventDefault()} onClick={() => run(editor)}>{name}</Button>)}</div>}
    </div>
  )
}

/** The small bar over selected words. The bar above the page and the keys do the same, so it is there for the mouse alone. */
function Over({ editor, link }: { editor: Editor; link: Do }) {
  const is = useEditorState({ editor, selector: ({ editor: e }) => ({ ...Object.fromEntries([...OVER, BLOCKS[1], BLOCKS[2]].map((b) => [b.name, !!b.on?.(e)])), Link: e.isActive("link") }) as Record<string, boolean> })
  const all: Omit<Command, "says">[] = [...OVER, { name: "Link", Icon: Link, run: link }, BLOCKS[1], BLOCKS[2]]
  return (
    <BubbleMenu editor={editor} className="page-over" aria-hidden options={{ placement: "top", offset: 8 }} shouldShow={({ editor: e, state: { selection: s } }) => e.isFocused && s instanceof TextSelection && !s.empty && !e.isActive("codeBlock")}>
      {all.map(({ name, Icon, run }) => <button key={name} type="button" tabIndex={-1} title={name} data-on={is[name] || undefined} onMouseDown={(e) => e.preventDefault()} onClick={() => run(editor)}><Icon /></button>)}
    </BubbleMenu>
  )
}

/** The handle beside the block under the mouse: a new block below it, or drag it elsewhere. By keyboard it is / and Alt with an arrow. */
function Grip({ editor }: { editor: Editor }) {
  const [at, setAt] = useState<{ pos: number; top: number } | null>(null), box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const around = box.current!.parentElement!
    const over = (e: MouseEvent) => {
      if (e.buttons) return
      const top = around.getBoundingClientRect().top
      let hit: typeof at = null
      editor.state.doc.forEach((_, pos) => {
        const r = (editor.view.nodeDOM(pos) as HTMLElement | null)?.getBoundingClientRect?.()
        if (r && e.clientY >= r.top - 6) hit = { pos, top: r.top - top }
      })
      setAt(hit)
    }
    const away = () => setAt(null)
    around.addEventListener("mousemove", over)
    around.addEventListener("mouseleave", away)
    editor.on("update", away)
    return () => { around.removeEventListener("mousemove", over); around.removeEventListener("mouseleave", away); editor.off("update", away) }
  }, [editor])
  const add = () => { const n = at && editor.state.doc.nodeAt(at.pos); if (n) c(editor).insertContentAt(at.pos + n.nodeSize, { type: "paragraph" }).setTextSelection(at.pos + n.nodeSize + 1).insertContent("/").run() }
  return (
    <div ref={box} className="page-grip" aria-hidden hidden={!at} style={{ top: at?.top }}>
      <button type="button" tabIndex={-1} title="Add a block below" onClick={add}><Plus /></button>
      <button type="button" tabIndex={-1} title="Drag to move" draggable className="cursor-grab" onDragStart={(e) => {
        const { view } = editor, dom = view.nodeDOM(at!.pos) as HTMLElement
        view.dispatch(view.state.tr.setSelection(NodeSelection.create(view.state.doc, at!.pos)))
        const slice = view.state.selection.content()
        e.dataTransfer.setData("text/html", view.serializeForClipboard(slice).dom.innerHTML)
        e.dataTransfer.effectAllowed = "move"
        e.dataTransfer.setDragImage(dom, 0, 0)
        view.dragging = { slice, move: true }
      }} onDragEnd={() => { editor.view.dragging = null; setAt(null) }}><GripVertical /></button>
    </div>
  )
}
