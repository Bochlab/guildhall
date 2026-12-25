import { type Fragment, type Schema, Slice } from "@tiptap/pm/model"
import type { EditorProps, EditorView } from "@tiptap/pm/view"
import { print } from "./bridge"

// Cut, copy and paste. As HTML a block loses what only the file knows, such as the text of a diagram or the kind of a box,
// so what is copied carries its blocks too. Another site can write them as well: they are taken only when every one, and what
// it holds, is what a page can have.

const BLOCKS = "data-blocks"

/** Whether a selection is a few words of one paragraph, cell or code block. */
function words({ content, openStart, openEnd }: Slice) {
  for (let all = content, k = 0; all.childCount === 1 && k < openStart && k < openEnd; all = all.firstChild!.content, k++) if (all.firstChild!.isTextblock) return true
  return false
}

function copy(view: EditorView, e: ClipboardEvent) {
  const slice = view.state.selection.content()
  if (!slice.size || !e.clipboardData) return false
  const { dom, text } = view.serializeForClipboard(slice), all = document.createElement("div")
  all.setAttribute(BLOCKS, JSON.stringify(slice))
  all.append(...dom.childNodes)
  // A few words go elsewhere as they are, and whole blocks as Markdown, which a page also reads.
  let plain = text
  try { if (!words(slice)) plain = print(slice.content) } catch { /* cells of a table, without the table */ }
  e.preventDefault()
  e.clipboardData.clearData()
  e.clipboardData.setData("text/html", all.outerHTML)
  e.clipboardData.setData("text/plain", plain)
  if (e.type === "cut") view.dispatch(view.state.tr.deleteSelection().scrollIntoView().setMeta("uiEvent", "cut"))
  return true
}

/** Blocks in blocks, at most. Nobody writes that many, and thousands would take saving longer than it has. */
const DEEP = 50
function walk(all: Fragment, left = DEEP) {
  if (all.childCount && !left) throw new RangeError("too deep")
  all.forEach((n) => {
    // The link of Tiptap names no kinds itself, and an address that is no text breaks the drawing.
    for (const { attrs, type } of n.marks) if (type.name === "link" && (typeof attrs.href !== "string" || typeof (attrs.title ?? "") !== "string")) throw new RangeError("not a link")
    walk(n.content, left - 1)
  })
}

/** Throws unless a page can hold these blocks. The first and the last may be cut off, start and end levels deep. */
function check(all: Fragment, start: number, end: number) {
  if (!all.childCount && (start || end)) throw new RangeError("cut deeper than it goes")
  all.forEach((n, _, i) => {
    const from = i ? 0 : start, to = i < all.childCount - 1 ? 0 : end
    if (n.isBlock && n.marks.length) throw new RangeError("marks on a " + n.type.name)
    if (!from && !to) return n.check()
    if (n.isLeaf || !n.type.contentMatch.fillBefore(n.content, true)) throw new RangeError("not what a " + n.type.name + " holds")
    n.content.forEach((c) => { if (!n.type.allowsMarks(c.marks)) throw new RangeError("marks in a " + n.type.name) })
    check(n.content, Math.max(0, from - 1), Math.max(0, to - 1))
  })
}

/** The blocks that data-blocks holds, or null unless a page can hold every one. */
export function taken(data: string, schema: Schema) {
  try {
    const slice = Slice.fromJSON(schema, JSON.parse(data))
    for (const open of [slice.openStart, slice.openEnd]) if (!Number.isInteger(open) || open < 0) throw new RangeError("not a depth")
    walk(slice.content)
    check(slice.content, slice.openStart, slice.openEnd)
    return slice.size ? slice : null
  } catch { return null }
}

const parsed = (html: string) => new DOMParser().parseFromString(html, "text/html").body // it runs nothing
/** The blocks that a copy of a page carries, when the copy is all there is. */
function carried(html: string, schema: Schema) {
  const body = parsed(html), copied = body.children.length === 1 && body.firstElementChild!, data = copied && copied.getAttribute(BLOCKS)
  if (!data || copied.textContent.trim() !== body.textContent.trim()) return null
  return taken(data, schema)
}

/** The pictures of a paste or a drop. An office program puts one of the text beside the text: then the text counts. */
export const pictures = (d: DataTransfer | null) => (parsed(d?.getData("text/html") ?? "").textContent.trim() ? [] : [...(d?.files ?? [])].filter((f) => f.type.startsWith("image/")))

export function clipboard(): EditorProps {
  let blocks: Slice | null = null
  return {
    handleDOMEvents: { copy, cut: copy },
    transformPastedHTML: (html, view) => { blocks = carried(html, view.state.schema); return html },
    transformPasted: (slice) => { const s = blocks ?? slice; blocks = null; return s },
  }
}
