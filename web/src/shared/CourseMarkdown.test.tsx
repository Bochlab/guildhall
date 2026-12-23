import { renderToReadableStream, renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import { CourseMarkdown } from "./CourseMarkdown"

test("raw HTML and scripts in a Course page show as text, and only the Course's own images load", () => {
  const html = renderToStaticMarkup(
    <CourseMarkdown courseId={7} path="pages/intro.md" text={'<script>alert(1)</script>\n\n<b>bold</b> ![map](../img/map.png) ![far](https://example.com/x.png) [x](javascript:alert(1))'} />,
  )
  expect(html).not.toContain("<script")
  expect(html).not.toContain("<b>")
  expect(html).toContain('src="/api/courses/7/files/img/map.png"')
  expect(html).not.toContain("example.com")
  expect(html).not.toContain("javascript:")
})

function render(text: string) {
  return renderToStaticMarkup(<CourseMarkdown courseId={7} path="lesson.md" text={text} />)
}

test("a reference page has a keyboard-scrollable table, static tasks and labelled notes", () => {
  const html = render("| Term | Meaning |\n| --- | --- |\n| `r` | Read |\n\n- [ ] Verify\n\n> [!WARNING]\n> Keep **both** copies.")
  expect(html).toContain('role="region" aria-label="Scrollable table"')
  expect(html).toContain('tabindex="0"><table>')
  expect(html).toContain("<th>Term</th>")
  expect(html).toContain("<td><code>r</code></td>")
  expect(html).toContain('type="checkbox" disabled')
  expect(html).toContain("Warning</strong>")
  expect(html).toContain("<strong>both</strong>")
  expect(html).not.toContain("[!")
  expect(render("> Ordinary quote")).toContain("<blockquote>")
})

async function renderCode(text: string) {
  const stream = await renderToReadableStream(<CourseMarkdown courseId={7} path="lesson.md" text={text} />)
  await stream.allReady
  return new Response(stream).text()
}

test("a console session distinguishes commands from literal output and offers command-only copy", async () => {
  const html = await renderCode('```console\n$ echo "hi"\n<iframe>\n$ pwd\n/tmp\n```')
  expect(html.match(/class="prompt"/g)).toHaveLength(2)
  expect(html).toContain('class="hljs-string"')
  expect(html).toContain("&lt;iframe&gt;")
  expect(html).toContain("Copy commands")
})

test("highlight only known languages, keeping code inert and whitespace intact", async () => {
  expect(await renderCode('```bash\necho "<img>"\n```')).toContain("&lt;img&gt;")
  expect(await renderCode('```python\nreturn 42\n```')).toContain('class="hljs-keyword"')
  expect(await renderCode('```unknown\n  <a>  \n```')).toContain("  &lt;a&gt;  ")
})

test("a standalone diagram opens its local file at full size without nesting links", () => {
  expect(render("![Map](map.png)")).toContain('<a href="/api/courses/7/files/map.png"')
  expect(render("[![Map](map.png)](guide)")).toMatch(/<a href="guide"[^>]+><img/)
  expect(render("![Map](https://example.com/map.png)")).not.toContain("<a ")
})

test("a dollar session keeps hash-prefixed file contents out of the clipboard", async () => {
  const html = await renderCode("```console\n$ cat cleanup.sh\n# rm -rf old backups first\n$ pwd\n/tmp\n```")
  expect(html.match(/class="prompt"/g)).toHaveLength(2)
  expect(html).toContain("# rm -rf old backups first")
  expect(await renderCode("```console\n# whoami\nroot\n```")).toContain('class="prompt"># ')
})

test("continued lines stay in the highlighted command", async () => {
  const html = await renderCode("```console\n$ echo \\\n    'more'\nmore\n```")
  expect(html).toContain('class="hljs-string"')
})

test("fragment links and footnotes stay on the page", () => {
  const html = render("[here](#here) and a note[^1]\n\n[^1]: Read this.")
  expect(html).toContain('href="#here"')
  expect(html).toContain('data-footnote-ref')
  expect(html).not.toContain('target="_blank"')
  expect(render("[away](https://example.org)")).toContain('target="_blank"')
})

test("lowercase callouts separate the label from the message", () => {
  expect(render("> [!note]\n> Read this.")).toContain("Note</strong> Read this.")
})
