// The words of a diagram, as internal/catalog/diagram.go checks them, and where its boxes and lines go. Only a page
// with a diagram loads this.

export type Box = { name: string; detail: string }
export type Link = { from: number; to: number; arrow: boolean; label: string }
export type Read = { alt: string; boxes: Box[]; links: Link[] }

/** What a new diagram says of itself until its Author does. */
export const SAMPLE = "What the diagram shows."

/** The most a diagram holds, as Check has it. */
export const MOST = { boxes: 30, links: 60 }
const MAX = 40, long = (s: string) => [...s].length > MAX

/** The diagram a text describes, or nothing when it is not one: Check says why. */
export function readDiagram(text: string): Read | undefined {
  const boxes: Box[] = [], links: Link[] = []
  let alt = ""
  for (const raw of text.split("\n")) {
    const line = raw.trim()
    if (!line) continue
    if (!alt) {
      alt = /^alt:(.*)$/.exec(line)?.[1].trim() ?? ""
      if (!alt || [...alt].length > 300) return
      continue
    }
    const cut = line.indexOf(": "), way = cut < 0 ? line : line.slice(0, cut), label = cut < 0 ? "" : line.slice(cut + 2).trim()
    const parts = ` ${way} `.split(/[ \t]+(->|--)[ \t]+/)
    if (long(label) || line.endsWith(":") || (cut >= 0 && parts.length < 3)) return
    let was = -1
    for (let i = 0; i < parts.length; i += 2) {
      const m = /^([^():]+?)(?:[ \t]*\(([^()]+)\))?$/.exec(parts[i].trim())
      if (!m || long(m[1]) || long(m[2] ?? "")) return
      let at = boxes.findIndex((b) => b.name === m[1])
      if (at < 0) at = boxes.push({ name: m[1], detail: "" }) - 1
      if (m[2]) boxes[at].detail = m[2]
      if (at === was) return
      if (i) links.push({ from: was, to: at, arrow: parts[i - 1] === "->", label })
      was = at
    }
  }
  return boxes.length && boxes.length <= MOST.boxes && links.length <= MOST.links ? { alt, boxes, links } : undefined
}

/** The text of a diagram, which readDiagram reads as the same one. */
export function writeDiagram({ alt, boxes, links }: Read) {
  const told = new Set<number>()
  const box = (i: number) => {
    const name = boxes[i].name.trim(), detail = boxes[i].detail.trim(), first = !told.has(i)
    told.add(i)
    return first && detail ? `${name} (${detail})` : name
  }
  const says = (label: string) => { const s = label.replace(/[\s:]+$/, "").trim(); return s && ": " + s } // a line cannot end in a colon
  return [`alt: ${alt.trim()}`, ...links.map((l) => `${box(l.from)} ${l.arrow ? "->" : "--"} ${box(l.to)}${says(l.label)}`), ...boxes.flatMap((_, i) => (told.has(i) ? [] : [box(i)]))].join("\n")
}

/** What keeps a drawing from being a diagram, in words for whoever draws it. */
export function wrongWith(d: Read) {
  const names = d.boxes.map((b) => b.name.trim()), twin = names.find((n, i) => n && names.indexOf(n) !== i)
  if (!d.alt.trim()) return "it does not say what it shows"
  if (names.includes("")) return "a box has no name"
  if (twin) return `two boxes are called ${twin}`
  const again = readDiagram(writeDiagram(d))
  if (again?.boxes.length !== d.boxes.length || again.links.length !== d.links.length) return "its text cannot say this. Look at the name of each box and the words of each line"
}

/** What stands in a row: a box, or the place where a line passes, with its label. */
type Spot = { row: number; w: number; x: number; near: number[]; label?: string }
export type Drawn = {
  width: number; height: number
  boxes: (Box & { x: number; y: number; w: number; h: number })[]
  lines: { path: string; /** a place on it */ mid: { x: number; y: number }; head?: { x: number; y: number; up: boolean }; label?: { x: number; y: number; w: number; text: string } }[]
}

const GAP = 28, CHAR = 7.6, SMALL = 6.8

/** Boxes in rows, from what comes first down to what it leads to; each line passes the rows between by a place of its own. */
export function drawDiagram({ boxes, links }: Read): Drawn {
  // A line back to an earlier box is laid out the other way round, so the rows have an order.
  const state: number[] = boxes.map(() => 0), back = new Set<Link>()
  const visit = (b: number) => {
    state[b] = 1
    for (const l of links) if (l.from === b) { if (state[l.to] === 1) back.add(l); else if (!state[l.to]) visit(l.to) }
    state[b] = 2
  }
  boxes.forEach((_, b) => { if (!state[b]) visit(b) })
  const ways = links.map((l) => (back.has(l) ? [l.to, l.from] : [l.from, l.to]))
  const rank = boxes.map(() => 0)
  for (let i = 0; i < boxes.length; i++) for (const [a, b] of ways) rank[b] = Math.max(rank[b], rank[a] + 1)

  const spots: Spot[] = boxes.map((b, i) => ({ row: rank[i] * 2, w: Math.max(90, Math.max([...b.name].length * CHAR, [...b.detail].length * SMALL) + 28), x: 0, near: [] }))
  const join = (a: number, b: number) => { spots[a].near.push(b); spots[b].near.push(a) }
  const routes = ways.map(([a, b], i) => {
    const route = [a]
    for (let row = rank[a] * 2 + 1; row < rank[b] * 2; row++) {
      const label = row === rank[a] * 2 + 1 && links[i].label || undefined
      route.push(spots.push({ row, w: label ? [...label].length * SMALL + 14 : 8, x: 0, near: [], label }) - 1)
    }
    route.push(b)
    route.slice(1).forEach((s, k) => join(route[k], s))
    return route
  })

  const rows: number[][] = Array.from({ length: Math.max(...spots.map((s) => s.row)) + 1 }, () => [])
  spots.forEach((s, i) => rows[s.row].push(i))
  // Lines cross less when each thing stands in the order of what it is joined to in the row before, then after.
  const middle = (i: number, row: number) => {
    const at = spots[i].near.filter((n) => spots[n].row === row).map((n) => rows[row].indexOf(n) / rows[row].length)
    return at.length ? at.reduce((a, b) => a + b) / at.length : rows[spots[i].row].indexOf(i) / rows[spots[i].row].length
  }
  const sort = (r: number, by: number) => { const m = new Map(rows[r].map((i) => [i, middle(i, by)])); rows[r].sort((a, b) => m.get(a)! - m.get(b)!) }
  for (let turn = 0; turn < 6; turn++) {
    for (let r = 1; r < rows.length; r++) sort(r, r - 1)
    for (let r = rows.length - 2; r >= 0; r--) sort(r, r + 1)
  }
  // Each goes as near the middle of what it is joined to as its neighbours in the row let it.
  const apart = (a: number, b: number) => (spots[a].w + spots[b].w) / 2 + GAP
  const place = (row: number[], want: number[]) => {
    const left = [...want], right = [...want]
    for (let k = 1; k < row.length; k++) left[k] = Math.max(want[k], left[k - 1] + apart(row[k - 1], row[k]))
    for (let k = row.length - 2; k >= 0; k--) right[k] = Math.min(want[k], right[k + 1] - apart(row[k], row[k + 1]))
    row.forEach((i, k) => { spots[i].x = (left[k] + right[k]) / 2 })
  }
  rows.forEach((row) => place(row, row.map(() => 0)))
  for (let turn = 0; turn < 24; turn++) {
    for (const row of turn % 2 ? rows.toReversed() : rows) {
      place(row, row.map((i) => { const n = spots[i].near; return n.length ? n.reduce((a, x) => a + spots[x].x, 0) / n.length : spots[i].x }))
    }
  }
  const min = Math.min(...spots.map((s) => s.x - s.w / 2)), max = Math.max(...spots.map((s) => s.x + s.w / 2))
  const tops: number[] = [], tall = rows.map((row, r) => (r % 2 ? (row.some((i) => spots[i].label) ? 64 : 44) : row.some((i) => boxes[i]?.detail) ? 54 : 38))
  tall.reduce((y, h, r) => { tops[r] = y; return y + h }, 2)
  const X = (i: number) => Math.round(spots[i].x - min + 2)
  return {
    width: Math.ceil(max - min + 4), height: tall.reduce((a, b) => a + b, 4),
    boxes: boxes.map((b, i) => ({ ...b, x: X(i) - spots[i].w / 2, y: tops[spots[i].row], w: spots[i].w, h: tall[spots[i].row] })),
    lines: routes.map((route, k) => {
      const first = route[0], end = route.at(-1)!, from = tops[spots[first].row] + tall[spots[first].row], to = tops[spots[end].row]
      let path = `M${X(first)} ${from}`, x = X(first), y = from
      const go = (nx: number, ny: number) => { path += nx === x ? `V${ny}` : `C${x} ${(y + ny) / 2} ${nx} ${(y + ny) / 2} ${nx} ${ny}`; x = nx; y = ny }
      for (const s of route.slice(1, -1)) {
        const { row } = spots[s]
        if (row % 2) go(X(s), tops[row] + tall[row] / 2)
        else { go(X(s), tops[row]); go(X(s), tops[row] + tall[row]) }
      }
      go(X(end), to)
      const l = links[k], up = back.has(l), half = route[route.length >> 1], at = route.find((s) => spots[s].label)
      return {
        path, mid: { x: X(half), y: tops[spots[half].row] + tall[spots[half].row] / 2 }, head: l.arrow ? { x: X(up ? first : end), y: up ? from : to, up } : undefined,
        label: at === undefined ? undefined : { x: X(at), y: tops[spots[at].row] + tall[spots[at].row] / 2, w: spots[at].w, text: l.label },
      }
    }),
  }
}
