import { expect, test } from "vitest"
import css from "./index.css?raw"

const sources = import.meta.glob<string>(["./**/*.{ts,tsx}", "!./**/*.test.*"], { query: "?raw", import: "default", eager: true })

/** A color, a size of text or a class of Tailwind's own that is off here and would draw nothing. */
const OWN = /(?<![&\w])#(?:[0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})\b(?![\w-])|\b(?:rgba?|hsla?|oklch)\(|\btext-(?:\[[\d.]+(?:px|rem|em)\]|(?:xs|sm|base|lg|\d?xl)\b)|\b(?:bg|text|border|ring|fill)-(?:black|white|foreground|muted-foreground|[a-z]+-\d00?)\b/gi

test("no page or component names a color or a text size of its own", () => {
  expect(Object.keys(sources).length).toBeGreaterThan(80)
  const found = Object.entries(sources).flatMap(([f, s]) => (s.match(OWN) ?? []).filter((m) => !/^#\d+$/.test(m)).map((m) => `${f}: ${m}`))
  expect(found).toEqual([])
  expect(css.split("No color is written below this line.")[1].match(/#[0-9a-f]{3,8}\b|\brgba?\(/gi)).toBeNull()
})

/** Where the parts that draw a bar, a heading and a field are; everything else uses them, so that a page cannot drift. */
test("bars, headings and fields come from the shared parts", () => {
  const own = Object.entries(sources).flatMap(([f, s]) => [
    ...(f.endsWith("components/ui.tsx") ? [] : s.match(/className=(?:"|\{`)(?:[^"`]* )?prog[ "`].*/g) ?? []),
    // A section, a part, the name of a thing, or the title of a window; Home's and Portfolio's own are in their style sheets.
    ...(s.match(/<h[234][ >][^\n]*/g) ?? []).filter((h) => !/\b(?:section-title|part|name|side-title|bar|sr-only|home-next-copy|portfolio-heading)\b/.test(h)),
    // In the page editor's own boxes a choice is part of the text.
    ...(f.includes("/edit/page/") ? [] : (s.match(/<(?:select|textarea)\b[^>]*?className="[^"]*"/g) ?? []).filter((x) => !/className="(?:[^"]* )?input\b/.test(x))),
  ].map((m) => `${f}: ${m.slice(0, 120)}`))
  expect(own).toEqual([])
})

type Color = [number, number, number, number]
const hex = (h: string): Color => {
  const v = h.slice(1).replace(/^(.)(.)(.)$/, "$1$1$2$2$3$3")
  return [0, 2, 4, 6].map((i) => (i < v.length ? parseInt(v.slice(i, i + 2), 16) : 255)) as Color
}
const over = ([r, g, b, a]: Color, on: Color): Color => [...[r, g, b].map((x, i) => (x * a + on[i] * (255 - a)) / 255), 255] as Color
const light = (c: Color) => c.slice(0, 3).map((x) => x / 255).map((x) => (x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4)).reduce((n, x, i) => n + x * [0.2126, 0.7152, 0.0722][i], 0)
const contrast = (a: Color, b: Color) => { const [x, y] = [light(a), light(b)].sort((m, n) => n - m); return (x + 0.05) / (y + 0.05) }

/** The tokens of the one look. */
const start = css.indexOf("\n:root {\n  color-scheme")
const t = Object.fromEntries([...css.slice(start, css.indexOf("\n}", start)).matchAll(/--([\w-]+): ([^;]+);/g)].map((m) => [m[1], m[2]]))

test("WCAG AA contrast", () => {
  /** Every color of a token: a gradient has several. */
  const all = (name: string): Color[] => { const v = t[name]; expect(v, name).toBeTruthy(); return v.startsWith("var(--") ? all(v.slice(6, -1)) : v.match(/#[0-9a-f]+/g)!.map(hex) }
  const low: string[] = []
  const pair = (fg: string, ground: string, least: number, under = "bg") => {
    for (const g of all(ground)) {
      const on = over(g, all(under)[0]), n = contrast(over(all(fg)[0], on), on)
      if (n < least) low.push(`${fg} on ${ground}: ${n.toFixed(2)}`)
    }
  }
  for (const g of ["bg", "panel", "control", "hover", "active", "fill", "window", "window-bar", "bar", "next", "here"]) {
    for (const fg of ["ink", "muted", "accent"]) pair(fg, g, 4.5)
  }
  for (const g of ["bg", "panel", "control", "hover", "active", "fill", "window"]) {
    for (const fg of ["danger", "gold", "green", "blue", "violet", "pink", "orange"]) pair(fg, g, 4.5)
    for (const fg of ["border", "red"]) pair(fg, g, 3)
  }
  for (const g of ["primary", "grad"]) pair("on-primary", g, 4.5)
  pair("on-art", "art", 4.5)
  expect(low).toEqual([])
})
