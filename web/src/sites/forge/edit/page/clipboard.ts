import type { Schema } from "@tiptap/pm/model"
import { Slice } from "@tiptap/pm/model"
import type { EditorProps, EditorView } from "@tiptap/pm/view"
import { print } from "./bridge"

// Cut, copy and paste. As HTML a block loses what only the file knows, such as the text of a diagram or the kind of a box,
// so what is copied carries its blocks too. They are data: the schema checks every one, and they show as any other block.

const BLOCKS = "data-blocks"

function copy(view: EditorView, e: ClipboardEvent) {
  const slice = view.state.selection.content()
  if (!slice.size || !e.clipboardData) return false
  const { dom, text } = view.serializeForClipboard(slice), all = slice.content
  ;(dom.firstElementChild ?? dom).setAttribute(BLOCKS, JSON.stringify(slice))
  e.preventDefault()
  e.clipboardData.clearData()
  e.clipboardData.setData("text/html", dom.innerHTML)
  // A few words go elsewhere as they are, and whole blocks as Markdown, which a page also reads.
  let plain = text
  try { if (all.childCount > 1 || !all.firstChild!.isTextblock) plain = print(all) } catch { /* cells of a table, without the table */ }
  e.clipboardData.setData("text/plain", plain)
  if (e.type === "cut") view.dispatch(view.state.tr.deleteSelection().scrollIntoView().setMeta("uiEvent", "cut"))
  return true
}

const parsed = (html: string) => new DOMParser().parseFromString(html, "text/html") // it runs nothing
/** The blocks that a copy of a page carries. */
function carried(html: string, schema: Schema) {
  const data = parsed(html).querySelector(`[${BLOCKS}]`)?.getAttribute(BLOCKS)
  try { return data ? Slice.fromJSON(schema, JSON.parse(data)) : null } catch { return null }
}

/** The pictures of a paste or a drop. An office program puts one of the text beside the text: then the text counts. */
export const pictures = (d: DataTransfer | null) => (parsed(d?.getData("text/html") ?? "").body.textContent.trim() ? [] : [...(d?.files ?? [])].filter((f) => f.type.startsWith("image/")))

export function clipboard(): EditorProps {
  let blocks: Slice | null = null
  return {
    handleDOMEvents: { copy, cut: copy },
    transformPastedHTML: (html, view) => { blocks = carried(html, view.state.schema); return html },
    transformPasted: (slice) => { const s = blocks ?? slice; blocks = null; return s },
  }
}
