import { renderToStaticMarkup } from "react-dom/server"
import { getSchema } from "@tiptap/core"
import { Transform } from "@tiptap/pm/transform"
import { expect, test } from "vitest"
import { ReportEditor, ReportPreview } from "./ReportEditor"
import { open, save } from "./markdownBridge"
import { reportExtensions } from "./ReportWrite"

test("Write uses an inert schema and preserves unsupported blocks when editing nearby", () => {
  const schema = getSchema(reportExtensions)
  const literal = '![diagram](https://example.test/diagram.png)\n\n<script>alert(1)</script>'
  const text = `First line\nSecond line\n\n${literal}\n`
  const page = open(text, schema)
  expect(page.doc.firstChild?.child(1).type.name).toBe("softBreak")
  expect(page.doc.child(1).type.name).toBe("raw")
  expect(page.doc.child(2).type.name).toBe("raw")
  expect(schema.marks.link).toBeUndefined()
  expect(schema.nodes.image).toBeUndefined()
  const doc = new Transform(page.doc).insert(1, schema.text("Evidence: ")).doc
  expect(save(doc, page)).toBe(`Evidence: ${text}`)
})

test("Markdown mode keeps the textarea's accessible name, description and source", () => {
  const text = "First line\n  second line\n\n* some evidence  \n"
  const html = renderToStaticMarkup(<ReportEditor label="Portfolio" describedBy="help" value={text} onChange={() => {}} initialMode="Markdown" />)
  expect(html).toMatch(/<textarea[^>]+aria-label="Portfolio"[^>]+aria-describedby="help"/)
  expect(html).toContain(text)
  expect(html).toContain('aria-pressed="true">Markdown</button>')
  expect(html).toContain('aria-pressed="false">Write</button>')
  expect(html).toContain('aria-pressed="false">Preview</button>')
})

test("read-only reports open in Preview", () => {
  const html = renderToStaticMarkup(<ReportEditor label="Portfolio" value="**Evidence**" onChange={() => {}} readOnly />)
  expect(html).toContain('aria-pressed="true">Preview</button>')
  expect(html).toContain("<strong>Evidence</strong>")
  expect(html).not.toContain("<textarea")
})

test("report preview formats writing and preserves line breaks in evidence", () => {
  const text = "## Findings\n\nFirst line\n  second line\n\n1. **Check** the *result*\n2. Read `log`\n\n```text\n  first\n  second\n```\n\n| Check | Result |\n| --- | --- |\n| A | OK |"
  const html = renderToStaticMarkup(<ReportPreview text={text} />)
  expect(html).toContain("<h3>Findings</h3>")
  expect(html).toContain("First line\nsecond line")
  expect(html).toContain("<strong>Check</strong> the <em>result</em>")
  expect(html).toContain("<code>log</code>")
  expect(html).toContain("<pre><code>  first\n  second</code></pre>")
  expect(html).toContain("<th scope=\"col\">Check</th>")
})

test("untrusted report Markdown displays links, images, HTML and diagrams as text", () => {
  const text = [
    "![screenshot](https://example.test/screenshot.png)",
    "[evidence](https://example.test/log)",
    "<https://example.test> www.example.test",
    "[ref][example]",
    "[example]: https://example.test/reference",
    '<iframe src="https://example.test"></iframe>',
    "<script>alert(1)</script>",
    "```diagram\nOne -> Two\n```",
  ]
  const html = renderToStaticMarkup(<ReportPreview text={text.join("\n\n")} />)
  expect(html).not.toMatch(/<(?:a|img|iframe|script|video|audio|svg)\b|<[^>]*\s(?:href|src)=/)
  expect(html).toContain(text[0])
  expect(html).toContain(text[1])
  expect(html).toContain("&lt;https://example.test&gt; www.example.test")
  expect(html).toContain(text[3])
  expect(html).toContain(text[4])
  expect(html).toContain("&lt;script&gt;alert(1)&lt;/script&gt;")
  expect(html).toContain("```diagram\nOne -&gt; Two\n```")
})
