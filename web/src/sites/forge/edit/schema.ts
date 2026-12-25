import { type Document, isAlias, isMap, isScalar, isSeq, type Node, type Scalar } from "yaml"

// Marks what the Ludus server would not take in a range config, and offers what it does, by the schema that this server
// gives. What it says is a hint while someone types: Check and Ludus decide. Of JSON Schema it knows what such a schema
// needs to name a mistake, and lets pass what it does not know.

export type Schema = {
  $ref?: string; definitions?: Record<string, Schema>; type?: string | string[]; description?: string
  properties?: Record<string, Schema>; additionalProperties?: boolean | Schema; required?: string[]; items?: Schema | Schema[]
  enum?: unknown[]; minimum?: number; maximum?: number; pattern?: string; anyOf?: Schema[]; oneOf?: Schema[]
}
export type Mistake = { from: number; to: number; says: string; /** the key that was meant */ meant?: string }

const real = (s: Schema | undefined, root: Schema): Schema => {
  for (let k = 0; s?.$ref && k < 10; k++) {
    const { $ref, ...own } = s
    s = { ...root.definitions?.[$ref.replace("#/definitions/", "")], ...own }
  }
  return s ?? {}
}
/** The ways a value may be written: the schema itself, or each of its choices. */
const ways = (s: Schema | undefined, root: Schema, deep = 0): Schema[] => {
  const r = real(s, root), more = [...(r.anyOf ?? []), ...(r.oneOf ?? [])].map((x) => real(x, root)).filter((x) => x.type || x.enum || x.properties)
  return more.length && deep < 5 ? more.flatMap((x) => ways(x, root, deep + 1)) : [r]
}

/** How many letters to change to make b of a. */
function distance(a: string, b: string) {
  let row = Array.from({ length: b.length + 1 }, (_, i) => i)
  for (let i = 1; i <= a.length; i++) {
    const next = [i]
    for (let j = 1; j <= b.length; j++) next[j] = Math.min(row[j] + 1, next[j - 1] + 1, row[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1))
    row = next
  }
  return row[b.length]
}
export const nearest = (word: string, all: string[]) => all.map((k) => [distance(word, k), k] as const).filter(([n]) => n <= Math.max(2, word.length / 3)).sort((a, b) => a[0] - b[0])[0]?.[1]

const list = (words: unknown[]) => (words.length < 2 ? String(words[0] ?? "") : words.slice(0, -1).join(", ") + " or " + words.at(-1))
const typeOf = (n: Scalar) => (n.value === null ? "null" : typeof n.value === "number" ? (Number.isInteger(n.value) ? "integer" : "number") : typeof n.value)
const typesOf = (s: Schema) => (s.type === undefined ? [] : [s.type].flat())

/** What a scalar may be, in words. */
function wants(s: Schema): string[] {
  if (s.enum) return s.enum.map(String)
  const t = typesOf(s)[0]
  if (t === "boolean") return ["true", "false"]
  if (t === "integer" || t === "number") {
    const kind = t === "integer" ? "a whole number" : "a number"
    return [kind + (s.minimum !== undefined && s.maximum !== undefined ? ` from ${s.minimum} to ${s.maximum}` : "")]
  }
  return [t === "array" ? "a list" : t === "object" ? "a set of keys" : "a text"]
}
function takes(n: Scalar, s: Schema) {
  const is = typeOf(n), types = typesOf(s), v = n.value
  if (types.length && !types.includes(is) && !(is === "integer" && types.includes("number"))) return false
  if (s.enum && !s.enum.includes(v)) return false
  if (typeof v === "number" && (v < (s.minimum ?? -Infinity) || v > (s.maximum ?? Infinity))) return false
  if (typeof v === "string" && s.pattern) { try { return new RegExp(s.pattern, "u").test(v) } catch { return true } }
  return true
}

const THINGS: Record<string, string> = { "ludus/*": "A VM", "network/rules/*": "A rule", "": "A range config" }

export function mistakes(doc: Document, schema: Schema): Mistake[] {
  const out: Mistake[] = []
  const say = (n: Node, says: string, meant?: string) => { if (n.range) out.push({ from: n.range[0], to: Math.max(n.range[1], n.range[0] + 1), says, meant }) }
  const look = (n: unknown, s: Schema, path: string[], key?: Node) => {
    if (n === null || n === undefined || isAlias(n)) return
    const all = ways(s, schema), kind = isMap(n) ? "object" : isSeq(n) ? "array" : ""
    if (isScalar(n)) {
      if (n.value === null) return // still being typed
      if (!all.some((w) => takes(n, w))) say(n, `${path.at(-1)} is ${all.some((w) => typesOf(w).includes("string") && w.pattern) ? "not written the way Ludus reads it" : list(all.flatMap(wants))}.`)
      return
    }
    const fits = all.filter((w) => !typesOf(w).length || typesOf(w).includes(kind))
    if (!fits.length) return say(key ?? n as Node, `${path.at(-1)} is ${list(all.flatMap(wants))}.`)
    if (isSeq(n)) {
      const of = fits[0].items
      if (of) n.items.forEach((x, i) => look(x, Array.isArray(of) ? of[i] ?? of[0] : of, [...path.slice(0, -1), path.at(-1) ?? "", "*"]))
      return
    }
    if (!isMap(n)) return
    const known: Record<string, Schema> = Object.assign({}, ...fits.map((w) => w.properties))
    const what = THINGS[path.join("/")] ?? path.filter((p) => p !== "*").at(-1)!
    const has = n.items.map((p) => String((p.key as Scalar)?.value))
    for (const p of n.items) {
      const k = p.key as Scalar, name = String(k?.value)
      if (known[name]) look(p.value, known[name], [...path, name], k)
      else if (name !== "<<" && fits.every((w) => w.additionalProperties === false)) {
        const meant = nearest(name, Object.keys(known).filter((x) => !has.includes(x)))
        say(k, `${what} has no "${name}".`, meant)
        if (meant) has.push(meant) // one mark for one mistake
      }
    }
    if (has.includes("<<")) return
    const at = (n.items[0]?.key ?? n) as Node
    const lacks = fits.length === 1 ? (fits[0].required ?? []).filter((k) => !has.includes(k)) : []
    if (lacks.length) say(at, `${what} needs ${lacks.join(", ")}.`)
    // One of several keys, such as the system of a VM.
    const r = real(s, schema), one = (r.oneOf ?? []).map((x) => x.required).filter((x) => x?.length === 1).map((x) => x![0])
    if (one.length > 1 && has.filter((k) => one.includes(k)).length !== 1) say(at, `${what} needs one of ${list(one)}.`)
  }
  look(doc.contents, schema, [])
  return out
}

const KEY = /^( *)((?:- +)*)([\w.<-]+) *:/
/** The keys around a place in the text, with * for an item of a list. column is where its own key begins. */
export function around(lines: string[], line: number, column: number, item = false): string[] {
  const path: string[] = []
  let need = column, dash = item ? column - 2 : -1
  for (let i = line - 1; i >= 0; i--) {
    const m = KEY.exec(lines[i])
    if (!m) continue
    const at = m[1].length + m[2].length
    if (dash < 0 && at === need && m[2]) dash = m[1].length
    else if (at < need && (dash < 0 || at <= dash)) {
      path.unshift(m[3], ...(dash < 0 ? [] : ["*"]))
      need = at
      dash = m[2] ? m[1].length : -1
    }
  }
  return path
}

export type Offer = { word: string; says?: string }
const at = (schema: Schema, path: string[]) => path.reduce<Schema[]>((all, k) => all.flatMap((s) => {
  const next = k === "*" ? [s.items].flat()[0] : s.properties?.[k]
  return next ? ways(next, schema) : []
}), ways(schema, schema))
/** The keys that go into what is at path. */
export const keysAt = (schema: Schema, path: string[]): Offer[] => Object.entries(Object.assign({}, ...at(schema, path).map((s) => s.properties)) as Record<string, Schema>).map(([word, s]) => ({ word, says: real(s, schema).description }))
/** The values that the key at path takes, where there are only a few. */
export const valuesAt = (schema: Schema, path: string[]): Offer[] => at(schema, path).flatMap((s) => (s.enum ?? (typesOf(s).includes("boolean") ? ["true", "false"] : []))).map((v) => ({ word: String(v) }))
