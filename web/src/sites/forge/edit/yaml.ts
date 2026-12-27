import { isAlias, isMap, isScalar, isSeq, parseDocument, type Document, type Node, type Pair, type Scalar, type YAMLMap, type YAMLSeq } from "yaml"

// Changes one thing in a YAML file and leaves every other character as it was: comments, order, quotes, keys Guildhall does
// not know. The parser says where each value is, and only that piece of the text is replaced. Every change goes through
// change(), which reads the result again and refuses it unless the file now says exactly what it said, with that one
// thing changed.

export type Path = (string | number)[]
export type Value = string | number | boolean | Value[] | { [key: string]: Value | undefined }

/** Why a form cannot make a change: it is made in the file instead. */
export class CannotWrite extends Error {}
const no = (why: string): never => { throw new CannotWrite(why) }

type Doc = Document.Parsed
// A byte order mark is no part of the text: a change puts it back.
const MARK = /^\ufeff/
// The forms ask for the same few texts again and again, and no one changes what is read.
const known = new Map<string, Doc>()
function read(s: string): Doc {
  s = s.replace(MARK, "")
  const d = known.get(s) ?? parseDocument(s, { keepSourceTokens: true })
  known.delete(s)
  known.set(s, d)
  if (known.size > 4) known.delete(known.keys().next().value!)
  return d
}
type AnyMap = YAMLMap<{ value: unknown; range: [number, number, number] }, Node | null>

/** What the text says; undefined when it is no YAML a form can show, as error says. */
export function values(text: string): { data?: unknown; error?: string; line?: number } {
  const d = read(text)
  const e = d.errors[0]
  if (e) return { error: e.code === "MULTIPLE_DOCS" ? "It holds more than one YAML document." : e.message.split("\n")[0], line: e.linePos?.[0].line }
  if (!isMap(d.contents)) return { error: "It is not a set of keys." }
  return { data: tree(d.contents, written, () => BY_HAND) }
}

/** By hand: a part of the file with an anchor, an alias, a merge key, a tag or a key that is no text. A form leaves it alone, and an alias is never followed. */
export const BY_HAND = Symbol("written by hand")
const isPlain = (n: Scalar) => n.type === "PLAIN"
const isKey = (k: unknown) => isScalar(k) && !k.anchor && !k.tag && k.value !== "<<" && typeof k.value !== "object"
function tree(n: unknown, leaf: (n: Scalar) => unknown, hand: (n: unknown) => unknown): unknown {
  if (n === null || n === undefined) return null
  if (isScalar(n) && !n.anchor && !n.tag) return leaf(n)
  if (isSeq(n) && !n.anchor) return n.items.map((x) => tree(x, leaf, hand))
  if (isMap(n) && !n.anchor && n.items.every((p) => isKey(p.key))) return Object.fromEntries(n.items.map((p) => [String((p.key as Scalar).value), tree(p.value, leaf, hand)]))
  return hand(n)
}

// The server reads YAML 1.1 (yaml.v3), and this parser 1.2: 010 is 8 there and 10 here. So a form shows a value as the
// text it is, which is what the server's text fields read too, and asks below what a number or a yes is to the server.
const written = (n: Scalar) => (n.value === null ? null : isPlain(n) ? n.source! : String(n.value))

/** What the server reads where it wants a number, or a yes or no. hand says why a form does not show it. */
export type Read<T> = { value?: T; hand?: string }
const scalarAt = (text: string, path: Path) => { const n = nodeAt(read(text), path); return isScalar(n) && n.value !== null ? n : undefined }

/** A plain value as yaml.v3 makes a number of it: a leading 0 is octal, and _ is left out. */
export function number(s: string): number | undefined {
  if (!/^[-+.\d]/.test(s)) return
  if (s.startsWith(".")) return /^\.\d+(_\d+)*([eE][-+]?\d+(_\d+)*)?$/.test(s) ? Number(s.replaceAll("_", "")) : undefined
  s = s.replaceAll("_", "")
  const based = /^([-+]?)0(?:([xX])([\da-fA-F]+)|([bB])([01]+)|[oO]?([0-7]+))$/.exec(s)
  if (based) return (based[1] === "-" ? -1 : 1) * (based[2] ? parseInt(based[3], 16) : based[4] ? parseInt(based[5], 2) : parseInt(based[6], 8))
  return /^[-+]?(\.\d+|\d+(\.\d*)?)([eE][-+]?\d+)?$/.test(s) ? Number(s) : undefined
}

export function numberAt(text: string, path: Path, whole: boolean): Read<number> {
  const n = scalarAt(text, path)
  if (!n) return {}
  const v = isPlain(n) ? number(n.source!) : undefined
  if (v === undefined) return { hand: "The file says " + written(n) }
  const value = whole ? Math.trunc(v) : v
  return { value, hand: value === Number(n.source) ? undefined : "Guildhall reads " + n.source + " as " + value }
}

export function yesAt(text: string, path: Path): Read<boolean> {
  const n = scalarAt(text, path)
  if (!n) return {}
  const s = written(n)!
  if (isPlain(n) && typeof n.value === "boolean") return { value: n.value }
  const yes = /^(y|Y|yes|Yes|YES|on|On|ON)$/.test(s)
  return yes || /^(n|N|no|No|NO|off|Off|OFF)$/.test(s) ? { value: yes, hand: "Guildhall reads " + s + " as " + (yes ? "ticked" : "not ticked") } : { hand: "The file says " + s }
}

/** What yaml.v3 takes for a time, for no number or for one without end: nothing a form means. */
const ODD = /^(\d{4}-\d{1,2}-\d{1,2}([Tt\s].*)?|[-+]?\.(inf|Inf|INF)|\.(nan|NaN|NAN))$/
/** Where the server takes a number or a word. */
export function anyAt(text: string, path: Path): Read<string> {
  const n = scalarAt(text, path)
  if (!n) return {}
  if (isPlain(n) && ODD.test(n.source!)) return { hand: "The file says " + n.source }
  const s = written(n)!, v = isPlain(n) ? number(s) ?? (typeof n.value === "boolean" ? n.value : undefined) : undefined
  return v === undefined || String(v) === s ? { value: s } : { value: String(v), hand: "Guildhall reads " + s + " as " + v }
}

/** What the text says, to compare it with another: numbers as numbers, and each part written by hand as what it says
 * with what its aliases stand for, by the anchor before them. */
export function says(text: string): unknown {
  const s = text.replace(MARK, ""), anchors = new Map<string, string>()
  const hand = (n: unknown): string => {
    if (n === null || n === undefined) return "~"
    if (isAlias(n)) return anchors.get(n.source) ?? "nothing"
    const x = n as Node & { anchor?: string; tag?: string }
    const what = isSeq(n) ? "[" + n.items.map(hand).join() + "]" : isMap(n) ? "{" + n.items.map((p) => hand(p.key) + ":" + hand(p.value)).join() + "}" : s.slice(x.range![0], endOf(s, x))
    // A short name for each, so that aliases of aliases stay small.
    const id = parts.get(what) ?? "#" + parts.size
    parts.set(what, id)
    if (x.anchor) anchors.set(x.anchor, id)
    return id
  }
  return tree(read(text).contents, (n) => n.value, (n) => ({ [HAND]: hand(n) }))
}
const HAND = "written by hand"
const parts = new Map<string, string>()

/** The line, from 1, where the value at path begins, or the nearest thing around it that is there. */
export function lineAt(text: string, path: Path): number {
  const d = read(text)
  for (let k = path.length; k > 0; k--) {
    const parent = nodeAt(d, path.slice(0, k - 1))
    const key = isMap(parent) ? pairOf(parent as AnyMap, path[k - 1])?.key : undefined
    const at = (key ?? (nodeAt(d, path.slice(0, k)) as Node | undefined))?.range?.[0]
    if (at !== undefined) return text.slice(0, at).split("\n").length
  }
  return 1
}

/** The first and the last line of what is at path. */
export function linesAt(text: string, path: Path): [number, number] {
  const from = lineAt(text, path), d = read(text), n = nodeAt(d, path)
  return [from, n?.range ? Math.max(from, text.slice(0, deepEnd(text, n)).split("\n").length) : from]
}

const nodeAt = (d: Doc, path: Path) => (path.length ? d.getIn(path, true) : d.contents) as Node | null | undefined
const pairOf = (m: AnyMap, key: string | number) => m.items.find((p) => p.key.value === key)
const lineStart = (s: string, i: number) => s.lastIndexOf("\n", i - 1) + 1
const lineEnd = (s: string, i: number) => { const n = s.indexOf("\n", i); return n < 0 ? s.length : n }
const column = (s: string, i: number) => i - lineStart(s, i)
const spaces = (n: number) => " ".repeat(n)

/** Where the value of n ends, without the line end after a block of text. */
function endOf(s: string, n: Node) {
  let e = n.range![1]
  if (isScalar(n) && (n.type === "BLOCK_LITERAL" || n.type === "BLOCK_FOLDED")) while (e > n.range![0] && /\s/.test(s[e - 1])) e--
  return e
}
const last = (p: Pair<unknown, unknown>) => (p.value ?? p.key) as Node
/** Where the last thing in n ends. */
function deepEnd(s: string, n: Node): number {
  if ((isMap(n) || isSeq(n)) && !n.flow && n.items.length) return deepEnd(s, isMap(n) ? last(n.items.at(-1)!) : (n.items.at(-1) as Node))
  return endOf(s, n)
}

const PLAIN = /^[A-Za-z_][A-Za-z0-9_ .,()/+-]*[A-Za-z0-9_.)]$|^[A-Za-z]$/
// Words another YAML reader takes for a yes, a no or nothing (Guildhall's and Ansible's read YAML 1.1).
const WORD = /^(true|false|yes|no|on|off|y|n|null|nan|inf)$/i
const CONTROL = /[\x00-\x08\x0b-\x1f\x7f-\x9f\u2028\u2029\ufeff\t]/

/** A value as text. was is how the one before was written, and pad the column of the key it belongs to. */
function scalar(v: string | number | boolean, { was = "", pad = 0, flow = false } = {}): string {
  if (typeof v !== "string") return String(v)
  if (!flow && v.includes("\n") && !/^\s|\n$|[ \t]\n/.test(v) && !CONTROL.test(v)) {
    return "|-\n" + v.split("\n").map((l) => l && spaces(pad + 2) + l).join("\n")
  }
  if (!/^["']./.test(was.replace(/^(""|'')$/, "")) && PLAIN.test(v) && !WORD.test(v) && !(flow && v.includes(","))) return v
  return JSON.stringify(v).replace(/[\x7f-\x9f\u2028\u2029\ufeff]/g, (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0"))
}

/** A new value after its "key:", with the space or line end before it. */
function after(v: Value, pad: number): string {
  if (Array.isArray(v)) return v.length ? "\n" + v.map((x) => item(x, pad + 2)).join("").trimEnd() : " []"
  if (typeof v === "object") return "\n" + spaces(pad + 2) + keys(v, pad + 2)
  return " " + scalar(v, { pad })
}
const keys = (v: { [key: string]: Value | undefined }, pad: number) =>
  Object.entries(v).filter(([, x]) => x !== undefined).map(([k, x]) => k + ":" + after(x!, pad)).join("\n" + spaces(pad))
/** A new list item, its dash at column pad. */
const item = (v: Value, pad: number): string => spaces(pad) + "- " + (Array.isArray(v) ? no("a list in a list") : typeof v === "object" ? keys(v, pad + 2) : scalar(v, { pad })) + "\n"

/** Writes the collections on one line around path over several, the outermost first, until what is at path is not on one line. */
function spread(s: string, path: Path): string {
  for (let turn = 0; turn < 50; turn++) {
    const d = read(s)
    let at = -1
    for (let k = 0; k <= path.length && at < 0; k++) {
      const n = nodeAt(d, path.slice(0, k))
      if ((isMap(n) || isSeq(n)) && n.flow && n.items.length) at = k
    }
    if (at < 0) return s
    const n = nodeAt(d, path.slice(0, at)) as AnyMap | YAMLSeq<Node>
    if (n.anchor || n.tag?.startsWith("!") && !n.tag.startsWith("!!")) no("an anchor or a tag")
    const [from, to] = n.range!
    const parts = n.items.map((x) => {
      const [a, b] = isMap(n) ? [((x as Pair).key as Node).range![0], last(x as Pair).range![1]] : (x as Node).range!
      return [a, b]
    })
    // Between the items is nothing but commas: a comment there would have no place to go.
    let gap = s.slice(from + 1, parts[0][0])
    parts.forEach(([, b], i) => { gap += s.slice(b, parts[i + 1]?.[0] ?? to - 1) })
    if (/[^\s,]/.test(gap)) no("a comment inside a list on one line")
    const up = at ? nodeAt(d, path.slice(0, at - 1)) : null
    const inItem = isSeq(up)
    const pad = inItem ? column(s, from) : isMap(up) ? column(s, pairOf(up as AnyMap, path[at - 1])!.key.range[0]) + 2 : 0
    const lines = parts.map(([a, b]) => (isSeq(n) ? "- " : "") + s.slice(a, b))
    const rest = s.slice(to, lineEnd(s, to)) // a comment behind it goes to its first line
    if (rest.trim() && !/^\s+#/.test(rest)) no("something behind a list on one line")
    if (inItem || !up) lines[0] += rest
    const head = inItem || !up ? s.slice(0, from) : s.slice(0, from).trimEnd() + rest + "\n" + spaces(pad)
    s = head + lines.join("\n" + spaces(pad)) + s.slice(lineEnd(s, to))
  }
  return no("too many lists in lists")
}

function set(s: string, path: Path, v: Value): string {
  const d = read(s)
  const n = nodeAt(d, path), key = path.at(-1)!
  const parent = nodeAt(d, path.slice(0, -1))
  const there = isMap(parent) ? pairOf(parent as AnyMap, key) : undefined
  if (n === undefined && !there) return isMap(parent) ? add(s, parent as AnyMap, String(key), v, path) : no("nothing to add it to")
  if (typeof v === "object" || (n && !isScalar(n))) {
    if (!there) return no("not a plain value")
    // Another shape than before: the key is written anew, in its place.
    if ((parent as YAMLMap).flow) return set(spread(s, path.slice(0, -1)), path, v)
    const from = there.key.range[1], end = n ? deepEnd(s, n) : s.indexOf(":", from) + 1
    return s.slice(0, from) + ":" + (typeof v === "object" ? after(v, column(s, there.key.range[0])) : " " + scalar(v, { pad: column(s, there.key.range[0]) })) + s.slice(end)
  }
  const flow = !!(parent as YAMLMap).flow
  const at = n?.range?.[0] ?? s.indexOf(":", there!.key.range[1]) + 1
  const pad = there ? column(s, there.key.range[0]) : column(s, at) - 2
  if (!n || n.range![0] === n.range![1]) return s.slice(0, at) + (/\s/.test(s[at - 1]) ? "" : " ") + scalar(v, { pad, flow }) + s.slice(at)
  let text = scalar(v, { was: s.slice(at, endOf(s, n)), pad, flow }), rest = s.slice(endOf(s, n))
  if (text.startsWith("|")) { // a comment behind the value stays on its line
    const c = /^[ \t]+#[^\n]*/.exec(rest)?.[0] ?? ""
    text = text.replace("\n", () => c + "\n")
    rest = rest.slice(c.length)
  }
  return s.slice(0, at) + text + rest
}

function add(s: string, m: AnyMap, key: string, v: Value, path: Path): string {
  if (!m.items.length) return no("an empty set of keys")
  if (m.flow && typeof v === "object") return set(spread(s, path.slice(0, -1)), path, v)
  if (m.flow) { const e = last(m.items.at(-1)!).range![1]; return s.slice(0, e) + ", " + key + ": " + scalar(v as string, { flow: true }) + s.slice(e) }
  const pad = column(s, m.items[0].key.range[0]), e = lineEnd(s, deepEnd(s, last(m.items.at(-1)!)))
  return s.slice(0, e) + "\n" + spaces(pad) + key + ":" + after(v, pad) + s.slice(e)
}

function unset(s: string, path: Path): string {
  const m = nodeAt(read(s), path.slice(0, -1)) as AnyMap
  const i = isMap(m) ? m.items.findIndex((p) => p.key.value === path.at(-1)) : -1
  if (i < 0) return s
  if (m.items.length < 2) return no("the only key there")
  const p = m.items[i], next = m.items[i + 1], from = p.key.range[0]
  if (m.flow) return i ? s.slice(0, last(m.items[i - 1]).range![1]) + s.slice(last(p).range![1]) : s.slice(0, from) + s.slice(next.key.range[0])
  if (next && s.slice(lineStart(s, from), from).trim()) return s.slice(0, from) + s.slice(next.key.range[0])
  return s.slice(0, lineStart(s, from)) + s.slice(Math.min(s.length, lineEnd(s, deepEnd(s, last(p))) + 1))
}

/** The text of each item of a list, the comments right above it with it, and what is around them. */
function itemsOf(s: string, q: YAMLSeq<Node>) {
  const dash = q.items.map((n) => {
    let i = n.range![0]
    while (i > 0 && (s[i] !== "-" || !/\s/.test(s[i + 1] ?? " ") || s.slice(lineStart(s, i), i).trim())) i--
    return i
  })
  const pad = column(s, dash[0])
  const starts = dash.map((i, k) => {
    let a = lineStart(s, i)
    if (!k) return a
    const min = lineEnd(s, deepEnd(s, q.items[k - 1])) + 1
    while (a > min) {
      const b = lineStart(s, a - 1), line = s.slice(b, a)
      if (/^ *#/.test(line) && line.indexOf("#") === pad) a = b
      else break
    }
    return a
  })
  const ends = q.items.map((n, k) => starts[k + 1] ?? Math.min(s.length, lineEnd(s, deepEnd(s, n)) + 1))
  return { pad, start: starts[0], end: ends.at(-1)!, texts: starts.map((a, k) => { const t = s.slice(a, ends[k]); return t.endsWith("\n") ? t : t + "\n" }) }
}

function list(s: string, path: Path, f: (texts: string[]) => string[], added?: Value): string {
  s = spread(s, path)
  const d = read(s), q = nodeAt(d, path)
  const m = nodeAt(d, path.slice(0, -1)) as AnyMap
  const key = isMap(m) ? pairOf(m, path.at(-1)!)?.key : undefined
  if (!isSeq(q) || !q.items.length) {
    if (added === undefined) return s
    if (q && !isSeq(q) && !(isScalar(q) && q.value === null)) return no("not a list")
    if (m && isMap(m) && m.flow && m.items.length) return list(spread(s, path.slice(0, -1)), path, f, added)
    return set(s, path, [added])
  }
  const p = itemsOf(s, q as YAMLSeq<Node>)
  const texts = [...f(p.texts), ...(added === undefined ? [] : [item(added, p.pad)])]
  if (!texts.length) return key ? s.slice(0, key.range[1]) + ": []\n" + s.slice(p.end) : no("a list with no key")
  const tail = s.slice(p.end), out = texts.join("")
  return s.slice(0, p.start) + (tail || s.endsWith("\n") ? out : out.replace(/\n$/, "")) + tail
}

const same = (a: unknown, b: unknown): boolean => Object.is(a, b) || (typeof a === "object" && typeof b === "object" && !!a && !!b && Array.isArray(a) === Array.isArray(b) &&
  Object.keys(a).length === Object.keys(b).length && Object.keys(a).every((k) => k in b && same((a as never)[k], (b as never)[k])))

function change(text: string, edit: (s: string) => string, want: (data: unknown) => void): string {
  const { error } = values(text)
  if (error) return no(error)
  if (parts.size > 1000) parts.clear()
  const mark = MARK.exec(text)?.[0] ?? "", before = says(text)
  let out: string
  try {
    out = edit(text.replace(MARK, ""))
  } catch (e) {
    if (e instanceof CannotWrite) throw e
    return no("it is written in a way the form does not know")
  }
  want(before)
  return values(out).error || !same(says(out), before) ? no("it is written in a way the form does not know, or an alias (*) elsewhere needs it where it is") : mark + out
}
type Tree = Record<string | number, unknown>
const inside = (data: unknown, path: Path) => path.reduce((a, k) => (a as Tree)?.[k], data) as Tree
const plain = (v: unknown): unknown => (Array.isArray(v) ? v.map(plain) : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).filter(([, x]) => x !== undefined).map(([k, x]) => [k, plain(x)])) : v)

/** Sets the value at path, or removes its key when v is undefined. The key may be new; what it is in must be there. */
export const setAt = (text: string, path: Path, v: Value | undefined) => (v === undefined
  ? change(text, (s) => unset(s, path), (o) => { const at = inside(o, path.slice(0, -1)); if (at) delete at[path.at(-1)!] })
  : change(text, (s) => set(s, path, v), (o) => { inside(o, path.slice(0, -1))[path.at(-1)!] = plain(v) }))

const items = (o: unknown, path: Path) => inside(o, path) as unknown as unknown[]
/** Adds an item at the end of the list at path, which may be empty or not there. */
export const addItem = (text: string, path: Path, v: Value) =>
  change(text, (s) => list(s, path, (t) => t, v), (o) => { inside(o, path.slice(0, -1))[path.at(-1)!] = [...(items(o, path) ?? []), plain(v)] })
export const removeItem = (text: string, path: Path, i: number) =>
  change(text, (s) => list(s, path, (t) => t.filter((_, k) => k !== i)), (o) => { items(o, path).splice(i, 1) })
const moved = <T,>(a: T[], i: number, j: number) => { const out = [...a]; out.splice(j, 0, ...out.splice(i, 1)); return out }
export const moveItem = (text: string, path: Path, i: number, j: number) =>
  change(text, (s) => list(s, path, (t) => moved(t, i, j)), (o) => { inside(o, path.slice(0, -1))[path.at(-1)!] = moved(items(o, path), i, j) })

/** Whether the list at path, or something around it, is written on one line, so that changing it spreads it over several. */
export function onOneLine(text: string, path: Path) {
  const d = read(text)
  return path.some((_, k) => { const n = nodeAt(d, path.slice(0, k + 1)); return (isMap(n) || isSeq(n)) && !!n.flow && n.items.length > 0 })
}

/** Replace existing, distinct scalar values in one parse and verification pass. */
export function replaceScalars(text: string, edits: { path: Path; value: string | number }[]) {
  return change(text, (s) => {
    const spans = edits.map(({ path, value }) => {
      const node = scalarAt(s, path)
      if (!node?.range || node.anchor || node.tag) return no("an address cannot be edited here")
      const start = node.range[0], stop = endOf(s, node)
      return { start, stop, out: scalar(value, { was: s.slice(start, stop), flow: true }) }
    }).sort((a, b) => a.start - b.start)
    let from = 0, result = ""
    for (const { start, stop, out } of spans) {
      if (start < from) return no("overlapping addresses")
      result += s.slice(from, start) + out
      from = stop
    }
    return result + s.slice(from)
  }, (o) => {
    for (const { path, value } of edits) inside(o, path.slice(0, -1))[path.at(-1)!] = value
  })
}
