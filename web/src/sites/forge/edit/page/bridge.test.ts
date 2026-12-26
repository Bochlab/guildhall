import { getSchema } from "@tiptap/core"
import type { Node } from "@tiptap/pm/model"
import { Transform } from "@tiptap/pm/transform"
import { expect, test } from "vitest"
import { blocks } from "./blocks"
import { open, save } from "./bridge"

const files = import.meta.glob<string>(["../../../../../../**/*.md", "!**/node_modules/**", "!**/dist/**", "!**/test-results/**"], { query: "?raw", import: "default", eager: true, exhaustive: true })
/** One page with what the files of this repository do not have. */
const ODD = `Title
=====

*  a star, *slanted* and __bold__
*  and [a link][ref], <b>HTML</b>

+ plus

  spread
+ [ ] half a list of boxes

1) one
1) one again

> [!warning]
> Lower case, and \`code with \\\` in it

> [!TIP]

| a | b |
|:--|--:|
| \`x\\|y\` | 1 |

![A picture](images/a.png "Its title") in a line  
after a hard break

~~~python title="x"
print("~")
~~~

\`\`\`diagram
alt: Two boxes
A -> B: goes
\`\`\`

<!-- a remark -->

[ref]: https://example.com
`
const pages = Object.entries({ ...files, "odd.md": ODD })
const schema = getSchema(blocks)
const lines = (a: string, b: string) => { const x = a.split("\n"), y = b.split("\n"); return Math.max(x.length, y.length) - x.filter((l, i) => l === y[i] || l === y.at(i - x.length)).length }

test("every page of the repository comes back as it was", () => {
  expect(pages.length).toBeGreaterThan(40)
  for (const [name, text] of pages) { const page = open(text, schema); expect(save(page.doc, page), name).toBe(text) }
})

test("a word more in a block changes the line it is in, and no other", () => {
  let raw = 0, edits = 0
  const wide: string[] = []
  for (const [name, text] of pages) {
    const page = open(text, schema)
    page.kept.forEach(({ node, src }, i) => {
      if (node.type.name === "raw") return void raw++
      // After the last text of the block.
      let end: { at: number; text: Node } | undefined
      node.descendants((n: Node, pos) => { if (n.isText) end = { at: pos + n.nodeSize, text: n } })
      if (!end) return
      edits++
      let at = end.at + 1
      for (let k = 0; k < i; k++) at += page.doc.child(k).nodeSize
      const now = save(new Transform(page.doc).insert(at, schema.text("word", end.text.marks)).doc, page)
      expect(now, `${name}: ${src}`).toContain("word")
      if (lines(text, now) > 1) wide.push(name + ": " + src)
    })
  }
  expect(edits).toBeGreaterThan(pages.length) // each page has blocks with text
  expect(raw).toBeLessThan(edits / 50)
  expect(wide).toEqual(["odd.md: 1) one\n1) one again"]) // it counts on from now on
}, 60_000) // hundreds of saves, which a busy machine takes its time for

test("what is no block here stays as it is, in a block of its own", () => {
  const kinds = open(ODD, schema).kept.map((k) => k.node.type.name)
  expect(kinds.filter((k) => k === "raw").length).toBeGreaterThanOrEqual(3)
  expect(kinds).toEqual(expect.arrayContaining(["alert", "table", "diagram", "codeBlock", "orderedList"]))
})

test("a block that is new, moved or gone leaves the others as they are", () => {
  const text = "# One\n\n\nTwo *two*\n\n* three\n"
  const page = open(text, schema), [a, b, c] = page.kept.map((k) => k.node)
  const of = (...all: Node[]) => save(schema.nodes.doc.create(null, all), page)
  expect(of(a, c)).toBe("# One\n\n* three\n")
  expect(of(a, b, open("> [!TIP]\n> New.", schema).doc.child(0), c)).toBe("# One\n\n\nTwo *two*\n\n> [!TIP]\n> New.\n\n* three\n")
  expect(of(c, a, b)).toContain("* three\n\n# One\n\n\nTwo *two*")
  // A new row leaves the way the others are written.
  const table = open("|a|b|\n|:--|--:|\n|1|2|\n|3|4|\n", schema), t = table.doc.child(0), row = t.child(1)
  expect(save(schema.nodes.doc.create(null, t.copy(t.content.addToEnd(row))), table)).toBe("|a|b|\n|:--|--:|\n|1|2|\n|3|4|\n| 1 | 2 |\n")
  expect(save(open("", schema).doc, open("", schema))).toBe("")
  expect(save(open("Hello.", schema).doc, open("", schema))).toBe("Hello.\n")
})
