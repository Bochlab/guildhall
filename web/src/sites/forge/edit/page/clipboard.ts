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

/** Throws unless a page can hold these blocks. The first and the last may be cut off, start and end levels deep. */
function check(all: Fragment, start: number, end: number) {
  if (!all.childCount && (start || end)) throw new RangeError("cut deeper than it goes")
  all.forEach((n, _, i) => {
    const from = i ? 0 : start, to = i < all.childCount - 1 ? 0 : end
    if (!from && !to) return n.check()
    if (n.isLeaf || !n.type.contentMatch.fillBefore(n.content, true)) throw new RangeError("not what a " + n.type.name + " holds")
    check(n.content, Math.max(0, from - 1), Math.max(0, to - 1))
  })
}

const parsed = (html: string) => new DOMParser().parseFromString(html, "text/html").body // it runs nothing
/** The blocks that a copy of a page carries, when the copy is all there is. */
export function carried(html: string, schema: Schema) {
  const body = parsed(html), copied = body.children.length === 1 && body.firstElementChild!, data = copied && copied.getAttribute(BLOCKS)
  if (!data || copied.textContent.trim() !== body.textContent.trim()) return null
  try {
    const slice = Slice.fromJSON(schema, JSON.parse(data))
    check(slice.content, slice.openStart, slice.openEnd)
    return slice.size ? slice : null
  } catch { return null }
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
