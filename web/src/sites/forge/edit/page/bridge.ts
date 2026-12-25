import type { JSONContent } from "@tiptap/core"
import type { Fragment, Node as Block, Schema } from "@tiptap/pm/model"
import type { Blockquote, ListItem, Nodes, PhrasingContent, Root, RootContent, Table } from "mdast"
import { fromMarkdown } from "mdast-util-from-markdown"
import { gfmFromMarkdown, gfmToMarkdown } from "mdast-util-gfm"
import { toMarkdown } from "mdast-util-to-markdown"
import { gfm } from "micromark-extension-gfm"
import { diff3Merge } from "node-diff3"

// Between the Markdown of a page and the document of its editor. The text of the file is the only state: every block keeps
// the text it was read from, and only the lines that an edit changes are written anew. The parser is the one that draws the
// page for a learner. bridge.test.ts opens, edits and saves every Markdown file of this repository.

export const parse = (text: string): Root => fromMarkdown(text, { extensions: [gfm()], mdastExtensions: [gfmFromMarkdown()] })

type Item = ListItem & { /** an empty line above it */ gap?: boolean | null }

/** like: the text it was before, whose way to write lists and emphasis goes on. */
function spell(node: RootContent, like = "") {
  const under = node.type === "heading" ? /\n *(=+|-+) *$/.exec(like)?.[0] : undefined
  const out = toMarkdown({ type: "root", children: [node] }, {
    bullet: (/^ *([*+-]) /m.exec(like)?.[1] ?? "-") as "-", emphasis: /(^|\W)_\w/.test(like) && !/(^|[^*])\*\w/.test(like) ? "_" : "*",
    rule: "-", listItemIndent: "one", resourceLink: false, setext: !!under,
    join: [(_, right, parent) => { const { gap } = right as Item; return parent.type === "list" && gap != null ? (gap ? 1 : 0) : undefined }],
    extensions: [gfmToMarkdown({ tablePipeAlign: false })],
  }).replace(/\n$/, "")
  if (under) return out.replace(/\n[=-]+$/, under)
  return node.type === "table" ? out.replace(/^\|[ |:-]+\|$/m, (r) => r.replace(/-+/g, "---")) : out
}

/** Markdown that has no block here: it is shown and edited as text. */
class Unknown extends Error {}
export const KINDS = ["NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION"]
const KIND = new RegExp(`^\\[!(${KINDS.join("|")})\\](?:\\n|$)`, "i")

type Marks = NonNullable<JSONContent["marks"]>
const inline = (nodes: PhrasingContent[], marks: Marks = []): JSONContent[] => nodes.flatMap((n): JSONContent[] => {
  const on = (type: string, of: PhrasingContent[], attrs?: Record<string, unknown>) => inline(of, [...marks, { type, attrs }])
  switch (n.type) {
    case "text": return n.value.split("\n").flatMap((s, i) => [...(i ? [{ type: "softBreak", marks }] : []), ...(s ? [{ type: "text", text: s, marks }] : [])])
    case "inlineCode": return [{ type: "text", text: n.value, marks: [...marks, { type: "code" }] }]
    case "strong": return on("bold", n.children)
    case "emphasis": return on("italic", n.children)
    case "delete": return on("strike", n.children)
    case "link": return on("link", n.children, { href: n.url, title: n.title ?? null })
    case "break": return [{ type: "hardBreak", marks }]
    case "image": return [{ type: "image", attrs: { src: n.url, alt: n.alt ?? "", title: n.title ?? null }, marks }]
  }
  throw new Unknown(n.type)
})

/** Whether an empty line stands between an item of a list and the one above it. */
const gapped = (items: ListItem[], k: number) => k > 0 && items[k].position!.start.line - items[k - 1].position!.end.line > 1

function block(n: RootContent): JSONContent {
  switch (n.type) {
    case "paragraph": return { type: "paragraph", content: inline(n.children) }
    case "heading": return { type: "heading", attrs: { level: n.depth }, content: inline(n.children) }
    case "thematicBreak": return { type: "horizontalRule" }
    case "code": return n.lang === "diagram" ? { type: "diagram", attrs: { source: n.value } }
      : { type: "codeBlock", attrs: { language: n.lang ?? null, meta: n.meta ?? null }, content: n.value ? [{ type: "text", text: n.value }] : [] }
    case "blockquote": {
      const p = n.children[0], t = p?.type === "paragraph" ? p.children[0] : undefined, m = t?.type === "text" && KIND.exec(t.value)
      if (p?.type !== "paragraph" || t?.type !== "text" || !m) return { type: "blockquote", content: n.children.map(block) }
      const rest = t.value.slice(m[0].length), first = [...(rest ? [{ ...t, value: rest }] : []), ...p.children.slice(1)]
      return { type: "alert", attrs: { kind: m[1] }, content: [...(first.length ? [{ ...p, children: first }] : []), ...n.children.slice(1)].map(block) }
    }
    case "list": {
      const items = n.children, task = items.some((i) => i.checked != null)
      if (task && !items.every((i) => i.checked != null)) throw new Unknown("a list where only some items have a box")
      return {
        type: task ? "taskList" : n.ordered ? "orderedList" : "bulletList", attrs: { ...(n.ordered && { start: n.start ?? 1 }), loose: items.some((_, k) => gapped(items, k)) },
        content: items.map((i, k) => ({ type: task ? "taskItem" : "listItem", attrs: { ...(task && { checked: i.checked }), spread: !!i.spread, gap: gapped(items, k) }, content: i.children.length ? i.children.map(block) : [{ type: "paragraph" }] })),
      }
    }
    case "table": return { type: "table", content: n.children.map((r, i) => ({ type: "tableRow", content: n.children[0].children.map((_, c) => ({ type: i ? "tableCell" : "tableHeader", attrs: { align: n.align?.[c] ?? null }, content: [{ type: "paragraph", content: inline(r.children[c]?.children ?? []) }] })) })) }
  }
  throw new Unknown(n.type)
}

const childrenOf = (n: Block) => { const all: Block[] = []; n.forEach((c) => all.push(c)); return all }
const AS = { bold: "strong", italic: "emphasis", strike: "delete", link: "link" } as const

function inlineOut(nodes: Block[], done: string[] = []): PhrasingContent[] {
  const out: PhrasingContent[] = []
  for (let i = 0; i < nodes.length;) {
    const n = nodes[i]
    // The mark that goes on for longest is the outer one.
    const [run] = (Object.keys(AS) as (keyof typeof AS)[]).filter((k) => !done.includes(k)).flatMap((name) => {
      const mark = n.marks.find((m) => m.type.name === name)
      if (!mark) return []
      let to = i + 1
      while (to < nodes.length && nodes[to].marks.some((m) => m.eq(mark))) to++
      return [{ name, mark, to }]
    }).sort((a, b) => b.to - a.to)
    if (run) {
      const children = inlineOut(nodes.slice(i, run.to), [...done, run.name])
      out.push(run.name === "link" ? { type: "link", url: run.mark.attrs.href as string, title: run.mark.attrs.title as string | null, children } : { type: AS[run.name], children } as PhrasingContent)
      i = run.to
      continue
    }
    const add: PhrasingContent = n.isText ? { type: n.marks.some((m) => m.type.name === "code") ? "inlineCode" : "text", value: n.text! }
      : n.type.name === "hardBreak" ? { type: "break" } : n.type.name === "image" ? { type: "image", url: n.attrs.src as string, alt: n.attrs.alt as string, title: n.attrs.title as string | null } : { type: "text", value: "\n" }
    // Text that belongs together is one node: what has to be escaped depends on what stands beside it.
    const last = out.at(-1)
    if (add.type === "text" && last?.type === "text") last.value += add.value
    else out.push(add)
    i++
  }
  return out
}

function blockOut(n: Block): RootContent {
  const a = n.attrs, within = <T extends Nodes>() => childrenOf(n).map(blockOut) as T[]
  switch (n.type.name) {
    case "paragraph": return { type: "paragraph", children: inlineOut(childrenOf(n)) }
    case "heading": return { type: "heading", depth: a.level as 1, children: inlineOut(childrenOf(n)) }
    case "horizontalRule": return { type: "thematicBreak" }
    case "codeBlock": return { type: "code", lang: a.language as string | null, meta: a.meta as string | null, value: n.textContent }
    case "diagram": return { type: "code", lang: "diagram", value: a.source as string }
    case "raw": return { type: "html", value: a.source as string }
    case "blockquote": return { type: "blockquote", children: within() }
    case "alert": {
      const [first, ...rest] = within<RootContent>(), sign = `[!${a.kind}]`
      const open = (value: string, more: PhrasingContent[] = []): RootContent => ({ type: "paragraph", children: [{ type: "html", value }, ...more] })
      return { type: "blockquote", children: (first?.type === "paragraph" ? [open(sign + "\n", first.children), ...rest] : [open(sign), ...(first ? [first] : []), ...rest]) as Blockquote["children"] }
    }
    case "bulletList": case "orderedList": case "taskList": return {
      type: "list", ordered: n.type.name === "orderedList", start: a.start as number, spread: a.loose as boolean,
      children: childrenOf(n).map((i): Item => ({ type: "listItem", checked: n.type.name === "taskList" ? !!i.attrs.checked : null, spread: i.attrs.spread as boolean, gap: i.attrs.gap as boolean, children: childrenOf(i).map(blockOut) as [] })),
    }
    case "table": return {
      type: "table", align: childrenOf(n.child(0)).map((c) => c.attrs.align as "left" | null),
      children: childrenOf(n).map((r): Table["children"][number] => ({ type: "tableRow", children: childrenOf(r).map((c) => ({ type: "tableCell", children: inlineOut(childrenOf(c).flatMap(childrenOf)) as [] })) })),
    }
  }
  throw new Unknown(n.type.name)
}
const written = (n: Block, like?: string) => (n.type.name === "raw" ? n.attrs.source as string : spell(blockOut(n), like))
/** Blocks as Markdown, for the clipboard. */
export const print = (all: Fragment) => { const out: string[] = []; all.forEach((n) => out.push(written(n))); return out.join("\n\n") }

/** What a text means, without where it stands and how it is spelled. */
const meaning = (text: string) => JSON.stringify(parse(text), (k, v: unknown) => (k === "position" || v === null ? undefined : v))

/** An edited block whose unchanged lines are spelled as they were: mine is the block now, base the one before it as this file
 * writes it, and was the text of that one. Only when it still means the same. */
function patched(mine: string, base: string, was: string) {
  const out = diff3Merge(mine.split("\n"), base.split("\n"), was.split("\n"), { excludeFalseConflicts: true }).flatMap((h) => {
    if (h.ok) return h.ok
    const { a, o, b } = h.conflict!
    if (o.length !== b.length) return a
    const end = o.length - a.length // a line may be new or gone: then those before and after it still stand for the old ones
    return a.map((l, i) => (l === o[i] ? b[i] : l === o[i + end] ? b[i + end] : l))
  }).join("\n")
  return meaning(out) === meaning(mine) ? out : mine
}

/** A page as it was read: each block with its text and what stood before it, and the end of the file. */
export type Page = { kept: { src: string; node: Block; before: string }[]; tail: string; doc: Block }

/** Reads a page. A block that could not be written back with the same meaning stays its own text. */
export function open(text: string, schema: Schema): Page {
  let at = 0
  const kept = parse(text).children.map((n) => {
    const from = n.position!.start.offset!, to = n.position!.end.offset!, src = text.slice(from, to), before = text.slice(at, from)
    at = to
    let node: Block | undefined
    try {
      node = schema.nodeFromJSON(block(n))
      node.check()
      const again = parse(written(node)).children
      if (again.length !== 1 || !schema.nodeFromJSON(block(again[0])).eq(node)) node = undefined
    } catch { node = undefined }
    return { src, before, node: node ?? schema.nodes.raw.create({ source: src }) }
  })
  return { kept, tail: text.slice(at), doc: schema.nodes.doc.create(null, kept.length ? kept.map((k) => k.node) : [schema.nodes.paragraph.create()]) }
}

/** The text of a page after an edit: a block that was not touched is as it was, and one that was changes only in the lines that differ. */
export function save(doc: Block, { kept, tail }: Page): string {
  const now = childrenOf(doc).filter((n) => n.type.name !== "paragraph" || n.childCount > 0)
  const free = new Set(kept.keys())
  const same = now.map((n) => {
    for (const i of free) if (kept[i].node === n || kept[i].node.eq(n)) { free.delete(i); return i }
    return -1
  })
  let out = "", last = -1
  now.forEach((n, k) => {
    let i = same[k], text: string
    if (i >= 0) text = kept[i].src
    else {
      const was = last + 1
      text = written(n, kept[was]?.src)
      if (free.has(was) && kept[was].node.type === n.type) {
        free.delete(was)
        i = was
        if (n.type.name !== "raw") text = patched(text, written(kept[was].node, kept[was].src), kept[was].src)
      }
    }
    out += (k === 0 ? (i === 0 ? kept[0].before : "") : i === last + 1 && i > 0 ? kept[i].before : "\n\n") + text
    if (i >= 0) last = i
  })
  return out + (tail || (out ? "\n" : ""))
}
