import { renderToReadableStream, renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import { MemoryRouter } from "react-router"
import type { Continue, LearnUnit } from "@/api/types"
import { Reading, ReadingText } from "./Activity"
import { CourseMarkdown } from "./CourseMarkdown"
import { leftOut, readingLinks, Units } from "./ToUnit"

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

const reading = { courseId: 7, path: "lesson.md", title: "A lesson" }

test("activity headings start one level below the displayed title or Instructions", () => {
  const text = "# A lesson\n\n## Prepare\n\n#### Run\n\n### Verify\n\n## Finish"
  for (const heading of ["", "Instructions"]) {
    const html = renderToStaticMarkup(<Reading {...reading} heading={heading} text={text} />)
    const start = heading ? 3 : 2
    expect(html).not.toContain("A lesson")
    expect(html.match(/<h[1-6]\b[^>]*>/g)?.map((tag) => Number(tag[2]))).toEqual([
      ...(heading ? [2] : []), start, start + 1, start + 1, start,
    ])
  }
  const lesson = renderToStaticMarkup(<Reading {...reading} heading="" text="## Prepare" />)
  expect(lesson).toContain('<h2 data-md-heading="2">Prepare</h2>')
})

test("reading below an h2 starts at h3 and generic drawer Markdown starts at h4", () => {
  const text = "## Prepare\n\n### Run\n\n#### Verify\n\n##### Review\n\n###### Finish"
  const html = renderToStaticMarkup(<ReadingText {...reading} text={text} />)
  expect(html.match(/<h[1-6]\b[^>]*>/g)?.map((tag) => Number(tag[2]))).toEqual([3, 4, 5, 6, 6])
  expect(render(text).match(/<h[1-6]\b[^>]*>/g)?.map((tag) => Number(tag[2]))).toEqual([4, 5, 6, 6, 6])
})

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

test("a table of three columns names each cell's heading, for a phone that shows it as cards", () => {
  const html = render("| You see | It means | Look at |\n| --- | --- | --- |\n| Nothing | A *wall* | The firewall |")
  expect(html).toContain('<table class="wide">')
  expect(html).toContain('<td data-label="Look at">The firewall</td>')
  expect(render("| A | B |\n| --- | --- |\n| 1 | 2 |")).not.toContain("data-label")
})

test("a link to a unit leads there in a Course, and is plain text while that is shut", () => {
  const units = [{ key: "one", kind: "page", title: "One", to: "/courses/c/one" }, { key: "lab", kind: "range", title: "Lab", to: "/courses/c/lab" }, { key: "shut", kind: "page", title: "Shut" }]
  const text = "[the lab](#lab) [shut](#shut)"
  const within = renderToStaticMarkup(<MemoryRouter><Units.Provider value={{ here: "one", units }}><CourseMarkdown courseId={7} path="lesson.md" text={text} /></Units.Provider></MemoryRouter>)
  expect(within).toContain('href="/courses/c/lab"')
  expect(within.match(/<a /g)).toHaveLength(1)
  // Beside a machine a link opens a tab of its own, as the machine's page would end.
  const beside = renderToStaticMarkup(<MemoryRouter><Units.Provider value={{ here: "one", units, apart: true }}><CourseMarkdown courseId={7} path="lesson.md" text={text} /></Units.Provider></MemoryRouter>)
  expect(beside).toContain('<a href="/courses/c/lab" target="_blank"')
  expect(render("[half off](#%ff)")).toContain("half off") // not an address, and the page still shows
  expect(within).toContain(" shut</p>")
})

test("the way on names what it leaves out: only what counts for nothing, up to the next step", () => {
  const u = (key: string, kind: string, satisfied?: boolean, blocked?: string) => ({ key, kind, title: key, au: 0, satisfied, blocked }) as LearnUnit
  const units = [u("read", "page", true), u("lab", "range", true), u("cards", "flashcards"), u("shut", "page", undefined, "no"), u("sheet", "page"), u("quiz", "quiz", false), u("more", "page")]
  const c = { id: 1, slug: "c", style: "course", units }
  const names = (at: number, next?: string) => leftOut({ ...c, next: next ? { unit: next } as Continue : undefined }, units[at]).map((x) => x.title)
  expect(names(1, "quiz")).toEqual(["cards", "sheet"])
  expect(names(2, "quiz")).toEqual(["sheet"])
  expect(names(4, "read")).toEqual([])
  expect(names(5)).toEqual(["more"])
})

async function renderCode(text: string) {
  const stream = await renderToReadableStream(<CourseMarkdown courseId={7} path="lesson.md" text={text} />)
  await stream.allReady
  return new Response(stream).text()
}

test("multiple scrollable regions have distinct names even when their headings repeat", async () => {
  const table = "| Name | Role |\n| --- | --- |\n| Birch | Member |"
  const diagram = "~~~diagram\nalt: Membership\nBirch -> Elm: member\n~~~"
  const html = await renderCode([table, diagram, table, diagram].join("\n\n"))
  const names = [...html.matchAll(/role="region" aria-label="([^"]+)"/g)].map((m) => m[1])
  expect(names).toHaveLength(4)
  expect(new Set(names).size).toBe(4)
})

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
  expect(html).toContain('aria-describedby="footnote-label"')
  expect(html).toContain('<h2 class="sr-only" id="footnote-label">Footnotes</h2>')
  expect(html).toContain('data-footnote-backref')
  expect(html).not.toContain('target="_blank"')
  expect(render("[away](https://example.org)")).toContain('target="_blank"')
})

test("lowercase callouts separate the label from the message", () => {
  expect(render("> [!note]\n> Read this.")).toContain("Note</strong> Read this.")
})

test("an inline page link leads to the reading on this version's outline without launching an activity", () => {
  const units = [{ key: "one", title: "One", to: "/courses/c/one" }]
  const c = { id: 7, slug: "c", style: "course", units: [{ key: "map", kind: "page" }, { key: "one", kind: "page", au: 0 }] as LearnUnit[] }
  const pages = readingLinks(c, false)
  expect(pages.has("one")).toBe(false)
  expect(readingLinks(c, true).get("map")).toBeUndefined()
  const text = "[see the map](#map) [notes](#notes)"
  const html = renderToStaticMarkup(<MemoryRouter><Units.Provider value={{ here: "one", units, pages }}><CourseMarkdown courseId={7} path="lesson.md" text={text} /></Units.Provider></MemoryRouter>)
  expect(html).toContain('href="/courses/c?v=7#reading-map"')
  expect(html).toContain('href="#notes"')
})
