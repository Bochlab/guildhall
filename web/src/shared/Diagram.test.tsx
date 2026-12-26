import { renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import Diagram from "./Diagram"
import { drawDiagram, readDiagram, writeDiagram, wrongWith } from "./diagramLayout"
import text from "../../../internal/catalog/testdata/diagrams.json?raw"

const cases = JSON.parse(text) as { text: string; error?: string; boxes?: number; links?: number }[]

test("a diagram is read as the server checks it", () => {
  for (const c of cases) {
    const d = readDiagram(c.text)
    expect(d && [d.boxes.length, d.links.length], c.text).toEqual(c.error ? undefined : [c.boxes, c.links])
  }
})

test("a diagram that is drawn is written so that it reads as the same one", () => {
  for (const c of cases.filter((x) => !x.error)) {
    const d = readDiagram(c.text)!, again = readDiagram(writeDiagram(d))!
    const named = ({ alt, boxes, links }: typeof d) => ({ alt, boxes: boxes.toSorted((a, b) => (a.name < b.name ? -1 : 1)), links: links.map((l) => ({ ...l, from: boxes[l.from].name, to: boxes[l.to].name })) })
    expect(named(again), c.text).toEqual(named(d))
  }
  // A box that no line reaches is there too, and what is under a name is said once.
  expect(writeDiagram({ alt: "a", boxes: [{ name: "A", detail: "x" }, { name: "B", detail: "" }, { name: "C", detail: "y" }], links: [{ from: 0, to: 1, arrow: true, label: "SSH" }, { from: 1, to: 0, arrow: false, label: "" }] }))
    .toBe("alt: a\nA (x) -> B: SSH\nB -- A\nC (y)")
})

test("what is typed into a drawing is taken as far as a text can say it, and the rest is named", () => {
  const box = (name: string, detail = "") => ({ name, detail })
  const two = { alt: "a", boxes: [box("A "), box("B", " ")], links: [{ from: 0, to: 1, arrow: true, label: "port: " }] }
  expect([writeDiagram(two), wrongWith(two)]).toEqual(["alt: a\nA -> B: port", undefined])
  expect(wrongWith({ ...two, links: [{ ...two.links[0], label: " : " }] })).toBeUndefined()
  expect(wrongWith({ ...two, alt: " " })).toMatch(/what it shows/)
  expect(wrongWith({ ...two, boxes: [box("A"), box(" ")] })).toMatch(/no name/)
  expect(wrongWith({ ...two, boxes: [box("A"), box("A ")] })).toMatch(/two boxes are called A/)
  expect(wrongWith({ ...two, links: Array(61).fill(two.links[0]) })).toBeTruthy()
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
