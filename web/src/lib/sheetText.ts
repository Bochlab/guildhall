import type { Nodes, Table } from "mdast"
import { fromMarkdown } from "mdast-util-from-markdown"
import { gfmFromMarkdown } from "mdast-util-gfm"
import { gfm } from "micromark-extension-gfm"

// A sheet as a text file, to paste from in an editor: commands as they are typed, without a mark of Markdown, and tables in
// columns.

/** The words of a node, on one line. */
const words = (n: Nodes): string => n.type === "break" ? " " : "value" in n ? n.value.replace(/\n/g, " ") : n.type === "image" ? n.alt ?? "" : "children" in n ? n.children.map(words).join("") : ""

function table({ children: rows }: Table) {
  const cells = rows.map((r) => r.children.map((c) => words(c).trim()))
  const wide = cells[0].map((_, k) => Math.max(...cells.map((r) => (r[k] ?? "").length)))
  const line = (r: string[]) => r.map((c, k) => (k < r.length - 1 ? c.padEnd(wide[k]) : c)).join("  ").trimEnd()
  return [line(cells[0]), wide.map((w) => "-".repeat(w)).join("  "), ...cells.slice(1).map(line)].join("\n")
}

function block(n: Nodes): string {
  switch (n.type) {
    case "root": return n.children.map(block).filter(Boolean).join("\n\n")
    case "heading": return `${"#".repeat(n.depth)} ${words(n)}`
    case "table": return table(n)
    case "code": return n.value
    case "list": return n.children.map((item, i) => {
      const mark = n.ordered ? `${(n.start ?? 1) + i}. ` : item.checked === null || item.checked === undefined ? "- " : item.checked ? "[x] " : "[ ] "
      return mark + item.children.map(block).join("\n").replace(/\n/g, "\n" + " ".repeat(mark.length))
    }).join("\n")
    case "blockquote": return n.children.map(block).join("\n").replace(/^\[!(\w+)\]\s*/, (_, kind: string) => `${kind[0].toUpperCase()}${kind.slice(1).toLowerCase()}: `)
    case "thematicBreak": case "definition": return ""
    default: return words(n)
  }
}

export const sheetText = (title: string, from: string, markdown: string) =>
  `# ${title}\n${from}\n\n${block(fromMarkdown(markdown, { extensions: [gfm()], mdastExtensions: [gfmFromMarkdown()] }))}\n`
