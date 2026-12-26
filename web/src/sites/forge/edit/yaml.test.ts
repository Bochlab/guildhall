import { describe, expect, test } from "vitest"
import { fileOf, textOf, withEndings } from "@/lib/forge"
import { addItem, BY_HAND, CannotWrite, lineAt, moveItem, numberAt, anyAt, removeItem, says, setAt, values, yesAt, type Path, type Value } from "./yaml"

// Every file as a data: URL, so that a picture's bytes stay as they are.
const urls = import.meta.glob<string>("../../../../../starter/**/*", { query: "?url&inline", import: "default", eager: true, exhaustive: true })
const files = Object.keys(urls).sort()
const base64 = (f: string) => urls[f].slice(urls[f].indexOf(";base64,") + 8)
const text = (f: string) => textOf(Uint8Array.from(atob(base64(f)), (c) => c.charCodeAt(0)).buffer)
/** Files as they once were in starter/. The .made.json files come from these alone, so a text changed in starter/ leaves them be. */
const samples = import.meta.glob<string>("./samples/*.yml", { query: "?raw", import: "default", eager: true, exhaustive: true })
const sample = (kind: string) => Object.keys(samples).filter((f) => f.includes(`/${kind}`)).sort().map((f) => samples[f])

const HAND = `# top
units:   # why
  # about a
  - key: a # first
    title: "A"

  # about b
  # two lines
  - {key: b, title: B, choices: [{key: x, text: X}, {key: y, text: "Y, or"}]} # flow
  -   key: c
      title: >-
        folded
        text
      other: [1, 2]
# tail
style:  course   # keep
nothing:
`
const NO_END = "a: 1\nlist:\n- x: 1\n  y: |\n    q\n\n- x: 2"

const VALUES: Value[] = ["plain", "with: colon", "# not a comment", "a # b", "yes", "0755", "1e3", "", " lead", "trail ", "it's", 'say "hi"', "{{ range_id }}-x", "two\nlines", "a\n\nb\n", "- dash",
  "*x", "&x", "!t", "%d", "@a", "null", "~", "ünï", "tab\there", "C:\\Users\\x", "a\n  b\n    c", "x\n", "\n", "2026-12-22", "1_000", "0x1F", "=", "<<", "a, b", "[x]", "{y}", "long ".repeat(40) + "end", "1:30",
  "\u0085", "end:", "?q", "|", ">", 7, true, 0.75]

/** Random changes to text, the same ones on every run: what it became, and how many were refused. */
function shake(text: string, seed: number, rounds: number) {
  const rnd = (n: number) => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return (seed >> 8) % n }
  const pick = <T,>(a: T[]) => a[rnd(a.length)]
  const at = (v: unknown, p: Path) => p.reduce((a, k) => (a as never)[k], v) as Record<string, unknown> & unknown[]
  const walk = (v: unknown, p: Path = []): { path: Path; list: boolean }[] => (v && typeof v === "object"
    ? [{ path: p, list: Array.isArray(v) }, ...Object.entries(v).flatMap(([k, x]) => walk(x, [...p, Array.isArray(v) ? Number(k) : k]))]
    : [{ path: p, list: false }])
  let refused = 0
  for (let n = 0; n < rounds; n++) {
    const data = structuredClone(says(text)), all = walk(data).filter((x) => x.path.length)
    const lists = all.filter((x) => x.list), leaves = all.filter((x) => typeof at(data, x.path) !== "object" || at(data, x.path) === null)
    if (!leaves.length) break
    const { path } = pick(leaves), up = path.slice(0, -1), key = path.at(-1)!, l = pick(lists)?.path, value = pick(VALUES)
    let run: () => string
    switch (rnd(6)) {
      case 0: case 1: run = () => setAt(text, path, value); at(data, up)[key as never] = value as never; break
      case 2: if (typeof key === "number") continue
        run = () => setAt(text, [...up, "new"], value); at(data, up)["new" as never] = value as never; break
      case 3: if (typeof key === "number") continue
        run = () => setAt(text, path, undefined); delete at(data, up)[key as never]; break
      case 4: { if (!l) continue
        const x = at(data, l), i = rnd(x.length || 1), j = rnd(x.length || 1)
        if (!x.length) continue
        run = () => moveItem(text, l, i, j); x.splice(j, 0, ...x.splice(i, 1)); break }
      default: { if (!l) continue
        const x = at(data, l), i = rnd(x.length || 1)
        if (rnd(2) && x.length) { run = () => removeItem(text, l, i); x.splice(i, 1) }
        else { const add = { key: "new", prompt: value, choices: [{ key: "a", text: pick(VALUES) }, { key: "b", text: "b" }] }; run = () => addItem(text, l, add); x.push(add) } }
    }
    try {
      text = run()
      expect(says(text)).toEqual(data)
    } catch (e) {
      if (!(e instanceof CannotWrite)) throw e
      refused++
    }
  }
  return { text, refused }
}

test("every file of starter/ comes back as it was, and a picture is never text", () => {
  expect(files.length).toBeGreaterThan(20)
  for (const f of files) {
    if (f.endsWith(".png")) expect(text(f), f).toBeUndefined()
    else {
      const raw = text(f)!
      expect(fileOf(withEndings(raw.replaceAll("\r\n", "\n"), raw)), f).toBe(base64(f))
    }
  }
})

test("random changes to every YAML file of starter/ do what they say and no more", () => {
  const made: { yaml: string; says: unknown }[] = []
  let refused = 0, rounds = 0
  /** Changes a file eight times over. The seed is its own, so that another file more or less changes nothing here. */
  const shaken = (s: string, seed: number) => {
    if (!values(s).data) return [] // a role's task file is a list, which no form shows
    return Array.from({ length: 8 }, (_, run) => { const r = shake(s, seed + run, 8); refused += r.refused; rounds += 8; return r.text })
  }
  for (const f of files.filter((f) => /\.ya?ml$/.test(f))) shaken(text(f)!, [...f].reduce((n, c) => (n * 31 + c.charCodeAt(0)) & 0xffffff, 7))
  ;[...sample(""), HAND, NO_END].forEach((s, i) => shaken(s, 100 * i).slice(0, 3).forEach((t) => made.push({ yaml: t, says: says(t) })))
  expect(refused, `refused of ${rounds}`).toBeLessThan(rounds / 100)
  // yaml_edit_test.go reads these with the reader the server uses: both must read the same.
  return expect(JSON.stringify(made, null, 1) + "\n").toMatchFileSnapshot("./yaml.made.json")
}, 30_000) // every YAML file of starter/, changed 64 times each

// How a value may be spelled that YAML 1.1, which the server reads, and 1.2 take for different things.
const SPELLED = ["0042", "1.50", "010", "1_0", "yes", "No", "on", "off", "y", "True", "0x1F", "0b11", "0o17", "08", "+5", "-3", "1e1", ".5", "1.9", "~", "null", "", "'7'", '"yes"', "'true'", "x", "1:30", "1.", "_1", "-010", "=", ".inf", "-.INF", ".nan", ".5_0", "2026-12-22"]
const COURSE = `title: 0042
description: ~
style: course
objectives: [1.50, yes, '010']
units:
  - {kind: quiz, key: 01, title: 1_0, pass_mark: 0.80, questions: [{key: 1, prompt: 1.50, answer: 010, weight: 010, choices: [{key: 010, text: 0042, feedback: 1.10}, {key: 8, text: no}]}, {key: q, prompt: p, answer: a, weight: 1_0, choices: []}, {key: f, kind: fill_in, prompt: 0x1, answers: [010, no], feedback: ~}, {key: o, kind: ordering, prompt: p, choices: [{key: 1, text: 2}], orders: [1]}]}
  - {kind: flashcards, key: c, title: 0x1, cards: [{key: 1, front: 010, back: no}]}
  - {kind: page, key: p, title: ~, page: 1.0, sheet: yes}
  - kind: range
    key: lab
    title: on
    minutes: 010
    pass_mark: .5
    submits: 0x2
    summary: 08
    checks:
      - {key: a, kind: flag, description: "1", points: 010, answer: 0042, required: yes}
      - {key: b, kind: state, description: d, points: 1.9, output: 1.50, required: off, command: "true"}
      - {key: c, kind: events, description: d, points: 1e1, event_id: 4_688, pattern: 0x10, required: True}
`
const DESIGN = `ludus:
  - {vm_name: 0042, hostname: 010, template: t, vlan: 010, ip_last_octet: 1_0, ram_gb: 1.50, cpus: 0o2}
  - {vm_name: b, hostname: yes, template: 1.0, vlan: 10, ip_last_octet: "7", ram_gb: 010, cpus: 2.9}
network:
  rules:
    - {name: 1, vlan_src: 010, vlan_dst: public, protocol: all, ports: 0x50, action: DROP}
    - {name: no, vlan_src: "010", vlan_dst: 1_0, protocol: all, ports: 80:90, action: DROP}
`
/** Every field the forms of Course.tsx and Design.tsx show, by its path, and how each reads it. A new one belongs here. */
const FIELDS: [RegExp, "text" | "whole" | "number" | "yes" | "any"][] = [
  [/^(title|description|style|objectives\/\d+)$/, "text"],
  [/^units\/\d+\/(kind|key|title|page|instructions|blueprint|summary|debrief|move_on)$/, "text"],
  [/^units\/\d+\/(minutes|submits)$/, "whole"], [/^units\/\d+\/pass_mark$/, "number"],
  [/^units\/\d+\/questions\/\d+\/(key|kind|prompt|answer|answers\/\d+|orders\/\d+|feedback|choices\/\d+\/(key|text|feedback))$/, "text"], [/^units\/\d+\/questions\/\d+\/weight$/, "whole"],
  [/^units\/\d+\/cards\/\d+\/(key|front|back)$/, "text"], [/^units\/\d+\/sheet$/, "yes"],
  [/^units\/\d+\/checks\/\d+\/(key|kind|description|expect|hints\/\d+|answer|vm|path|command|output|source|pattern)$/, "text"],
  [/^units\/\d+\/checks\/\d+\/(points|event_id)$/, "whole"], [/^units\/\d+\/checks\/\d+\/required$/, "yes"],
  [/^ludus\/\d+\/(vm_name|hostname|template)$/, "text"], [/^ludus\/\d+\/(vlan|ip_last_octet|cpus)$/, "whole"], [/^ludus\/\d+\/ram_gb$/, "number"],
  [/^network\/(inter_vlan_default|rules\/\d+\/(name|protocol|action))$/, "text"], [/^network\/rules\/\d+\/(vlan_src|vlan_dst|ports)$/, "any"],
]
/** What the forms say the server reads in each field; null is nothing. */
function fieldsOf(text: string) {
  const out: Record<string, unknown> = {}
  const walk = (v: unknown, p: Path) => {
    if (v && typeof v === "object") return Object.entries(v).forEach(([k, x]) => walk(x, [...p, Array.isArray(v) ? Number(k) : k]))
    const how = FIELDS.find(([r]) => r.test(p.join("/")))?.[1]
    if (how) {
      const r = how === "text" ? { value: v } : how === "yes" ? yesAt(text, p) : how === "any" ? anyAt(text, p) : numberAt(text, p, how === "whole")
      out[p.join("/")] = r.value ?? ("hand" in r && r.hand ? "?" : null) // ?: the form shows what is written and says no more
    }
  }
  walk(values(text).data, [])
  return out
}

test("a form shows what the server reads, or says that it does not", () => {
  expect(values("a: 0042\nb: 1.50\nc: yes\nd: '010'\ne: ~\n").data).toEqual({ a: "0042", b: "1.50", c: "yes", d: "010", e: null })
  expect(numberAt("a: 12\n", ["a"], true)).toEqual({ value: 12 })
  expect(numberAt("a: 010\n", ["a"], true)).toEqual({ value: 8, hand: "Guildhall reads 010 as 8" })
  expect(numberAt("a: 1_0\n", ["a"], true)).toEqual({ value: 10, hand: "Guildhall reads 1_0 as 10" })
  expect(numberAt("a: 1.9\n", ["a"], true)).toEqual({ value: 1, hand: "Guildhall reads 1.9 as 1" })
  expect(numberAt("a: 1.50\n", ["a"], false)).toEqual({ value: 1.5 })
  for (const s of ["'7'", ".inf", "-.INF", ".nan", "2026-12-22"]) expect(numberAt("a: " + s + "\n", ["a"], false)).toEqual({ hand: "The file says " + s.replaceAll("'", "") })
  expect(numberAt("a: .5_0\n", ["a"], false)).toEqual({ value: 0.5, hand: "Guildhall reads .5_0 as 0.5" })
  for (const s of [".inf", ".nan", "2026-12-22"]) expect(anyAt("a: " + s + "\n", ["a"])).toEqual({ hand: "The file says " + s })
  expect(setAt("a: .nan\nb: 1\n", ["b"], 2)).toBe("a: .nan\nb: 2\n")
  expect(yesAt("a: true\n", ["a"])).toEqual({ value: true })
  expect(yesAt("a: yes\n", ["a"])).toEqual({ value: true, hand: "Guildhall reads yes as ticked" })
  expect(anyAt("a: 010\n", ["a"])).toEqual({ value: "8", hand: "Guildhall reads 010 as 8" })

  const courses = sample("course-"), designs = sample("design-")
  const made: { yaml: string; design: boolean; fields: unknown }[] = []
  ;[...courses, COURSE, ...designs, DESIGN].forEach((source, i) => {
    const design = i > courses.length
    made.push({ yaml: source, design, fields: fieldsOf(source) })
    let seed = 7 * i + 1
    const rnd = (n: number) => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return (seed >> 8) % n }
    for (let run = 0; run < 12; run++) {
      let s = source
      for (let n = 0; n < 8; n++) {
        const all = Object.keys(fieldsOf(s)), at = all[rnd(all.length)].split("/").map((k) => (/^\d+$/.test(k) ? Number(k) : k))
        // A form writes a word there, and a hand then spells it another way.
        const to = setAt(s, at, "SPELLED").replace(/"?SPELLED"?/, () => SPELLED[rnd(SPELLED.length)])
        if (!values(to).error) s = to
      }
      made.push({ yaml: s, design, fields: fieldsOf(s) })
    }
  })
  // yaml_edit_test.go reads these into the types the server grades by.
  return expect(JSON.stringify(made, null, 1) + "\n").toMatchFileSnapshot("./fields.made.json")
}, 30_000) // every design and Course of samples/, 13 times each

test("an alias always has its anchor before it, and still stands for the same", () => {
  const all = "ludus:\n  - &a {vm_name: a}\n  - vm_name: b\n    ram_gb: &r 2\n  - *a\n  - {vm_name: c, ram_gb: *r}\n  - vm_name: d\n"
  const at = ["ludus"]
  expect(() => removeItem(all, at, 0)).toThrow(CannotWrite)
  expect(() => removeItem(all, at, 1)).toThrow(CannotWrite)
  expect(() => moveItem(all, at, 0, 3)).toThrow(CannotWrite)
  expect(() => moveItem(all, at, 3, 0)).toThrow(CannotWrite)
  expect(() => setAt(all, ["ludus", 1, "ram_gb"], 4)).toThrow(CannotWrite)
  expect(says(removeItem(all, at, 3))).toBeTruthy()
  expect(moveItem(all, at, 4, 0)).toContain("ludus:\n  - vm_name: d\n  - &a")
  // Two anchors of one name: moving one changes what the alias stands for.
  expect(() => moveItem("l:\n  - &a 1\n  - &a 2\n  - *a\n", ["l"], 0, 1)).toThrow(CannotWrite)
})

test("a byte order mark stays, and is no part of the first key", () => {
  expect(setAt("\ufefftitle: a\n", ["style"], "exam")).toBe("\ufefftitle: a\nstyle: exam\n")
  expect(addItem("\ufeffunits:\n  - key: a\n", ["units"], { key: "b" })).toBe("\ufeffunits:\n  - key: a\n  - key: b\n")
})

describe("a change keeps what is around it", () => {
  test("a value keeps its comment and quotes", () => {
    expect(setAt(HAND, ["units", 0, "key"], "z")).toBe(HAND.replace("key: a # first", "key: z # first"))
    expect(setAt(HAND, ["units", 0, "title"], "yes")).toBe(HAND.replace('"A"', '"yes"'))
    expect(setAt(HAND, ["style"], "exam")).toBe(HAND.replace("style:  course", "style:  exam"))
  })
  test("an item moves with the comments above it", () => {
    const out = moveItem(HAND, ["units"], 2, 1)
    expect(out.indexOf("key: c")).toBeLessThan(out.indexOf("# about b"))
    expect(out).toContain("  # about b\n  # two lines\n  - {key: b,")
  })
  test("a list on one line is spread, with the text of its items", () => {
    expect(addItem(HAND, ["units", 1, "choices"], { key: "z", text: "Z" })).toBe(HAND.replace('  - {key: b, title: B, choices: [{key: x, text: X}, {key: y, text: "Y, or"}]} # flow\n',
      '  - key: b # flow\n    title: B\n    choices:\n      - {key: x, text: X}\n      - {key: y, text: "Y, or"}\n      - key: z\n        text: Z\n'))
  })
  test("a text of several lines becomes a block", () => {
    expect(setAt("a: 1 # why\nb: 2\n", ["a"], "x\ny")).toBe("a: |- # why\n  x\n  y\nb: 2\n")
  })
  test("a list that is not there yet is begun, and one that ran out can be filled again", () => {
    const one = addItem("style: course\n", ["units"], { key: "a", media: [{ file: "x.mp4" }] })
    expect(one).toBe("style: course\nunits:\n  - key: a\n    media:\n      - file: x.mp4\n")
    expect(addItem(removeItem(one, ["units"], 0), ["units"], { key: "b" })).toBe("style: course\nunits:\n  - key: b\n")
  })
})

test("what is written by hand is left alone, and an alias is never followed", () => {
  const text = "base: &b {ram_gb: 2}\nludus:\n  - <<: *b\n    vm_name: a\n  - vm_name: b\n"
  expect(values(text).data).toEqual({ base: BY_HAND, ludus: [BY_HAND, { vm_name: "b" }] })
  expect(setAt(text, ["ludus", 1, "vm_name"], "c")).toBe(text.replace("vm_name: b", "vm_name: c"))
  let bomb = "a0: &a0 [x, x]\n"
  for (let i = 1; i < 40; i++) bomb += `a${i}: &a${i} [*a${i - 1}, *a${i - 1}]\n`
  expect(values(bomb).data).toBeDefined()
})

test("a file no form can show says why and where", () => {
  expect(values("a: 1\nb: [\n")).toMatchObject({ error: expect.any(String), line: expect.any(Number) })
  expect(values("a: 1\n---\nb: 2\n").error).toBe("It holds more than one YAML document.")
  expect(values("- a\n").error).toBe("It is not a set of keys.")
  expect(() => setAt("a: [\n", ["a"], "x")).toThrow(CannotWrite)
  expect(lineAt(HAND, ["units", 1, "title"])).toBe(9)
  expect(lineAt(HAND, ["units", 0, "nothing"])).toBe(4)
})
