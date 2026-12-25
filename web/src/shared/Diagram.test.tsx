import { renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import Diagram from "./Diagram"
import { drawDiagram, readDiagram } from "./diagramLayout"
import text from "../../../internal/catalog/testdata/diagrams.json?raw"

const cases = JSON.parse(text) as { text: string; error?: string; boxes?: number; links?: number }[]

test("a diagram is read as the server checks it", () => {
  for (const c of cases) {
    const d = readDiagram(c.text)
    expect(d && [d.boxes.length, d.links.length], c.text).toEqual(c.error ? undefined : [c.boxes, c.links])
  }
})

test("no two things in a row overlap, and a line past a row goes beside its boxes", () => {
  const d = drawDiagram(readDiagram("alt: a\nA -> B -> C -> D\nA -> D: straight there\nB -> D\nC -> A: and back\nE -- C\nF")!)
  for (const a of d.boxes) for (const b of d.boxes) if (a !== b && a.y === b.y) expect(Math.abs(a.x + a.w / 2 - b.x - b.w / 2)).toBeGreaterThanOrEqual((a.w + b.w) / 2)
  for (const b of d.boxes) {
    expect(b.x).toBeGreaterThanOrEqual(0)
    expect(b.x + b.w).toBeLessThanOrEqual(d.width)
  }
  expect(d.lines.filter((l) => l.head?.up)).toHaveLength(1)
  const row = d.boxes[1].y // the way from A to D passes the row of B
  const past = [...d.lines[3].path.matchAll(/ ([\d.]+) ([\d.]+)(?=[VC]|$)/g)].find((m) => Number(m[2]) === row)!
  expect(Math.abs(Number(past[1]) - d.boxes[1].x - d.boxes[1].w / 2)).toBeGreaterThan(d.boxes[1].w / 2)
})

test("what an Author writes is text in the picture, never markup", () => {
  const html = renderToStaticMarkup(<Diagram source={"alt: <img src=x>\n<script>alert</script> -> B: <b>x</b>"} />)
  expect(html).not.toMatch(/<(script|img|b)[ >]/)
  expect(html).toContain("&lt;script&gt;")
  expect(html).toContain("This diagram as text")
})
