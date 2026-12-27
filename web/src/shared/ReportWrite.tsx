import { Editor, Extension, Node } from "@tiptap/core"
import Heading from "@tiptap/extension-heading"
import { Fragment, Slice } from "@tiptap/pm/model"
import { Selection } from "@tiptap/pm/state"
import { EditorContent, useEditorState } from "@tiptap/react"
import StarterKit from "@tiptap/starter-kit"
import { Bold, Code, CodeXml, Heading2, Heading3, Italic, List, ListOrdered } from "lucide-react"
import { useLayoutEffect, useRef, useState, type ReactNode } from "react"
import { open, save } from "./markdownBridge"

const SoftBreak = Node.create({
  name: "softBreak",
  group: "inline",
  inline: true,
  selectable: false,
  renderHTML: () => ["br"],
})

const Raw = Node.create({
  name: "raw",
  group: "block",
  atom: true,
  addAttributes: () => ({ source: { default: "", rendered: false } }),
  renderHTML: ({ node }) => ["pre", ["code", String(node.attrs.source)]],
})

// The bridge keeps Markdown metadata on the nodes without putting it in the DOM.
const SourceDetails = Extension.create({
  name: "reportSourceDetails",
  addGlobalAttributes: () => [
    { types: ["codeBlock"], attributes: { meta: { default: null, rendered: false } } },
    { types: ["bulletList", "orderedList"], attributes: { loose: { default: false, rendered: false } } },
    { types: ["listItem"], attributes: { spread: { default: false, rendered: false }, gap: { default: false, rendered: false } } },
  ],
})

const ReportHeading = Heading.extend({
  renderHTML: ({ node, HTMLAttributes }) => [`h${Math.min(Number(node.attrs.level) + 1, 6)}`, HTMLAttributes, 0],
})

export const reportExtensions = [StarterKit.configure({ heading: false, link: false }), ReportHeading, SoftBreak, Raw, SourceDetails]

const tools = [
  { label: "Heading", Icon: Heading2, active: (e: Editor) => e.isActive("heading", { level: 2 }), run: (e: Editor) => e.chain().focus().toggleHeading({ level: 2 }).run() },
  { label: "Small heading", Icon: Heading3, active: (e: Editor) => e.isActive("heading", { level: 3 }), run: (e: Editor) => e.chain().focus().toggleHeading({ level: 3 }).run() },
  { label: "Bold", Icon: Bold, active: (e: Editor) => e.isActive("bold"), run: (e: Editor) => e.chain().focus().toggleBold().run() },
  { label: "Italic", Icon: Italic, active: (e: Editor) => e.isActive("italic"), run: (e: Editor) => e.chain().focus().toggleItalic().run() },
  { label: "Bulleted list", Icon: List, active: (e: Editor) => e.isActive("bulletList"), run: (e: Editor) => e.chain().focus().toggleBulletList().run() },
  { label: "Numbered list", Icon: ListOrdered, active: (e: Editor) => e.isActive("orderedList"), run: (e: Editor) => e.chain().focus().toggleOrderedList().run() },
  { label: "Inline code", Icon: Code, active: (e: Editor) => e.isActive("code"), run: (e: Editor) => e.chain().focus().toggleCode().run() },
  { label: "Code block", Icon: CodeXml, active: (e: Editor) => e.isActive("codeBlock"), run: (e: Editor) => e.chain().focus().toggleCodeBlock().run() },
]

function Format({ editor }: { editor: Editor }) {
  const { active, hasRaw } = useEditorState({ editor, selector: ({ editor: e }) => {
    let hasRaw = false
    e.state.doc.forEach((node) => { if (node.type.name === "raw") hasRaw = true })
    return { active: tools.map((tool) => tool.active(e)), hasRaw }
  } })
  return (
    <>
      <div role="group" aria-label="Formatting" className="flex flex-wrap gap-0.5">
        {tools.map(({ label, Icon, run }, i) => (
          <button key={label} type="button" className={`btn icon sm ${active[i] ? "normal" : "plain"}`}
            aria-label={label} title={label} aria-pressed={active[i]}
            onMouseDown={(event) => event.preventDefault()} onClick={() => run(editor)}>
            <Icon aria-hidden />
          </button>
        ))}
      </div>
      {hasRaw && <p className="text-small text-muted">Switch to Markdown to edit literal blocks.</p>}
    </>
  )
}

export default function ReportWrite({ value, onChange, label, describedBy, invalid, fallback }: {
  value: string
  onChange: (value: string) => void
  label: string
  describedBy?: string
  invalid?: boolean
  fallback: ReactNode
}) {
  const current = useRef<{ editor: Editor; value: string }>(null)
  const notify = useRef(onChange)
  const [editor, setEditor] = useState<Editor | null>(null)
  const [failed, setFailed] = useState(false)

  useLayoutEffect(() => { notify.current = onChange }, [onChange])
  useLayoutEffect(() => () => {
    current.current?.editor.destroy()
    current.current = null
  }, [])

  useLayoutEffect(() => {
    if (failed) return
    const attributes = {
      class: "md min-h-40 whitespace-break-spaces wrap-anywhere",
      role: "textbox",
      "aria-label": label,
      "aria-invalid": String(!!invalid),
      "aria-multiline": "true",
      ...(describedBy && { "aria-describedby": describedBy }),
    }
    if (current.current?.value === value) {
      current.current.editor.setOptions({ editorProps: { ...current.current.editor.options.editorProps, attributes } })
      return
    }

    // An external replacement starts a fresh undo history. An echo from onChange
    // keeps the existing instance, including its selection and unfinished blocks.
    current.current?.editor.destroy()
    const next = new Editor({
      extensions: reportExtensions,
      editorProps: {
        attributes,
        handleDOMEvents: {
          paste: (view, event) => {
            event.preventDefault()
            const plain = event.clipboardData?.getData("text/plain")
            if (plain) view.pasteText(plain, event)
            return true
          },
          drop: (_, event) => { event.preventDefault(); return true },
        },
        transformPastedHTML: () => "",
        clipboardTextParser: (plain, _, __, view) => {
          try { return Slice.maxOpen(open(plain, view.state.schema).doc.content) } catch {
            return new Slice(Fragment.from(view.state.schema.text(plain)), 0, 0)
          }
        },
      },
    })
    try {
      const source = open(value, next.schema)
      next.chain().setContent(source.doc, { emitUpdate: false })
        .command(({ tr }) => { tr.setSelection(Selection.atStart(tr.doc)); return true }).run()
      current.current = { editor: next, value }
      next.on("update", () => {
        const live = current.current
        if (live?.editor !== next) return
        const doc = next.state.doc
        const written = save(doc, source)
        const text = doc.eq(source.doc) ? value : value && !source.tail ? written.replace(/\n$/, "") : written
        if (live.value === text) return
        live.value = text
        notify.current(text)
      })
      setEditor(next)
    } catch {
      next.destroy()
      current.current = null
      setFailed(true)
    }
  }, [value, label, describedBy, invalid, failed])

  if (failed) return fallback
  return (
    <div className="space-y-1">
      {editor && <Format editor={editor} />}
      <div className="page-text input report-text"><EditorContent editor={editor} /></div>
    </div>
  )
}
