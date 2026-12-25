import { ArrowDown, ArrowUp, Plus, Trash2, Undo2 } from "lucide-react"
import { createContext, Fragment, type ReactNode, startTransition, useContext, useRef, useState } from "react"
import { Button, Input, Label, Note } from "@/components/ui"
import { plain } from "@/lib/forge"
import { type Work, useText } from "./work"
import { addItem, anyAt, BY_HAND, CannotWrite, lineAt, moveItem, numberAt, onOneLine, type Path, removeItem, setAt, type Value, values, yesAt } from "./yaml"

// The fields of the editor's forms. Each is one value of a YAML file, named by its path there, which is also the id of
// its element: that is how a problem Check found leads to it.

export type Go = (to: { at?: string; file?: string; line?: number }) => void
type Refused = { file: string; line: number; why: string }
/** What was removed last: item i of a list, and the files as they were and are. */
type Removed = { list: string; i: number; what: string; and: string; before: [path: string, text: string][]; after: [path: string, text: string | null][] }
export type Shared = {
  w: Work; go: Go; refused: Refused | null; setRefused: (r: Refused | null) => void
  removed: Removed | null; setRemoved: (r: Removed | null) => void
  /** Puts the focus into what is at a path, once it is on the page. */
  focus: (at: string) => void
}
export const Editing = createContext<Shared>(null!)

/** A YAML file as a form changes it. */
export function useYaml(file: string) {
  const { w, setRefused } = useContext(Editing)
  const t = useText(w, file)
  const read = typeof t.text === "string" ? values(t.text) : {}
  /** Changes the file; whether that could be done. at is where, for the message when it could not. */
  const run = (f: (text: string) => string, at: Path = []) => {
    const text = w.latest(file) ?? t.text!
    try {
      const spreads = onOneLine(text, at)
      const out = f(text)
      w.set(file, out)
      setRefused(null)
      if (spreads && !onOneLine(out, at)) w.setSaid("This list is now written over several lines in the file.")
      return true
    } catch (e) {
      if (!(e instanceof CannotWrite)) throw e
      setRefused({ file, line: lineAt(text, at), why: e.message })
      return false
    }
  }
  return {
    file, ...t, ...read, run,
    get: (at: Path): unknown => at.reduce<unknown>((a, k) => (a && typeof a === "object" ? (a as Record<string | number, unknown>)[k] : undefined), read.data),
    set: (at: Path, v: Value | undefined) => run((s) => setAt(s, at, v), at),
  }
}
export type Yaml = ReturnType<typeof useYaml>

/** Puts the focus on what is at a path of the form, or on its first field when it is one of several things. */
export function focusOn(e: HTMLElement) {
  for (let box = e.closest("details"); box; box = box.parentElement!.closest("details")) box.open = true
  const first = e.matches("li, div[data-item]") ? e.querySelector<HTMLElement>("input:not([type=radio]):not([type=checkbox]), select, textarea") : null
  ;(first ?? e).focus()
  e.scrollIntoView({ block: "center" })
}

/** The items of a list by their names, each with an id of its own that it keeps when it moves or is renamed. */
export function useIds(names: string[]) {
  const last = useRef<{ names: string[]; ids: number[]; next: number }>({ names: [], ids: [], next: 0 })
  const was = last.current
  if (names.length === was.names.length && names.every((n, i) => n === was.names[i])) return was.ids
  let next = was.next
  const free = new Set(was.ids)
  const take = (id: number | undefined) => (id !== undefined && free.delete(id) ? id : undefined)
  // The ones that stayed where they are, then those that moved, then the one that was renamed.
  const ids = names.map((n, i) => (n === was.names[i] ? take(was.ids[i]) : undefined))
  names.forEach((n, i) => { ids[i] ??= take(was.ids.find((id, k) => was.names[k] === n && free.has(id))) })
  if (names.length === was.names.length) names.forEach((_, i) => { ids[i] ??= take(was.ids[i]) })
  const all = ids.map((id) => id ?? next++)
  last.current = { names, ids: all, next }
  return all
}

/** What goes with an item that is removed: what names it, so that nothing means the next thing of that name. */
export type With = {
  /** changes the rest of the file, before the item goes */
  edit?: (s: string) => string
  /** takes the list with it, as its last */
  whole?: boolean
  /** other files, as they are and will be: null is gone */
  files?: () => [path: string, before: string, after: string | null][]
  /** in words */
  and?: string
}

/** Removes an item of a list, and offers to bring it back. */
export function useRemove(y: Yaml) {
  const { w, setRemoved } = useContext(Editing)
  return (list: Path, i: number, what: string, { edit = (s) => s, whole, files = () => [], and = "" }: With = {}) => {
    const before = w.latest(y.file) ?? y.text!
    let after = before, also: ReturnType<typeof files> = []
    if (!y.run((s) => { also = files(); return (after = whole ? setAt(edit(s), list, undefined) : removeItem(edit(s), list, i)) }, list)) return false
    also.forEach(([path, , text]) => w.set(path, text))
    setRemoved({ list: id(list), i, what, and, before: [[y.file, before], ...also.map(([p, b]): [string, string] => [p, b])], after: [[y.file, after], ...also.map(([p, , a]): [string, string | null] => [p, a])] })
    return true
  }
}

/** In place of item i of a list, while it is the last change: the way to bring it back. */
export function Undo({ y, list, i, go, as: Box = "div" }: { y: Yaml; list: Path; /** any item, when left out */ i?: number; go?: Go; as?: "div" | "li" }) {
  const { w, removed: r, setRemoved, focus } = useContext(Editing)
  const is = (path: string, text: string | null) => (path === y.file ? y.text === text : w.drafts[path] ? w.latest(path) === text : !w.d.files.some((f) => f.path === path))
  if (!r || r.list !== id(list) || (i !== undefined && r.i !== i) || !r.after.every(([p, t]) => is(p, t))) return null
  const at = r.list + "/" + r.i
  return (
    <Box data-undo className="flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-md border border-dashed bg-control px-3 py-2 text-small">
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{r.what[0].toUpperCase() + r.what.slice(1)} is removed{r.and && ", with " + r.and}.</span>
      <Button key={at + r.what} autoFocus variant="normal" size="sm" onClick={() => startTransition(() => { r.before.forEach(([p, t]) => w.set(p, t)); setRemoved(null); if (go) go({ at }); focus(at) })}><Undo2 aria-hidden /> Undo<span className="sr-only">: bring back {r.what}</span></Button>
    </Box>
  )
}

/** What a form could not write, and where to write it. */
export function RefusedNote() {
  const { refused: r, go } = useContext(Editing)
  return r && (
    <Note tone="warn" role="alert" className="mb-3">
      <p>This cannot be changed here: {r.why}. Nothing was changed.</p>
      <Button variant="normal" size="sm" className="mt-1.5" onClick={() => go({ file: r.file, line: r.line })}>Change it in the file, line {r.line}</Button>
    </Note>
  )
}

const id = (at: Path) => at.join("/")
type FieldProps = { y: Yaml; at: Path; label: ReactNode; hint?: ReactNode; className?: string }

/** The problem Check found in this field, while the file is as it was checked. */
function useProblem(y: Yaml, at: Path) {
  const { w } = useContext(Editing)
  return w.drafts[y.file] ? undefined : w.d.problems.find((p) => p.field === id(at) && p.path === y.file)?.message
}

function Field({ y, at, label, hint, className = "", hand, bad, children }: FieldProps & { /** why the form does not show the value */ hand?: string; /** what is wrong with it as it is now */ bad?: string; children: (aria: { id: string; "aria-describedby"?: string; "aria-invalid"?: true }) => ReactNode }) {
  const { go } = useContext(Editing)
  const found = useProblem(y, at), problem = bad ?? found
  const name = id(at)
  if (hand || y.get(at) === BY_HAND || (typeof y.get(at) === "object" && y.get(at) !== null)) return (
    <div className={"mt-3.5 " + className}>
      <p className="mb-1 text-small font-semibold">{label}</p>
      <Button id={name} variant="normal" size="sm" onClick={() => go({ file: y.file, line: lineAt(y.text!, at) })}>Written by hand: open the file</Button>
      {hand && <p className="mt-1 text-small text-muted">{hand}.</p>}
    </div>
  )
  const told = [problem && name + "-problem", hint && name + "-hint"].filter(Boolean).join(" ")
  return (
    <div className={"mt-3.5 min-w-0 " + className}>
      <Label htmlFor={name} className="mb-1.5 text-small font-semibold">{label}</Label>
      {children({ id: name, "aria-describedby": told || undefined, "aria-invalid": problem ? true : undefined })}
      {problem && <p id={name + "-problem"} className="mt-1 text-small text-danger">{problem}</p>}
      {hint && <p id={name + "-hint"} className="mt-1 text-small text-muted">{hint}</p>}
    </div>
  )
}

/** What is typed, while the file already holds it without the spaces around it. */
function useTyped(value: string, commit: (v: string) => void) {
  const [typed, setTyped] = useState(value)
  return { value: typed.trim() === value.trim() ? typed : value, onChange: (e: { target: { value: string } }) => { setTyped(e.target.value); commit(e.target.value.trim()) } }
}
const textOf = (v: unknown) => (v === undefined || v === null || typeof v === "symbol" ? "" : String(v))

/** A line of text, or several with rows. An optional one that is empty is not written. */
export function TextField({ rows, mono, optional, max, list, readOnly, number, ...p }: FieldProps & { bad?: string; /** a number or a word, written as a number when it is one */ number?: boolean; rows?: number; mono?: boolean; optional?: boolean; max?: number; list?: string; readOnly?: boolean }) {
  const typed = useTyped(textOf(p.y.get(p.at)), (v) => p.y.set(p.at, number && /^\d+$/.test(v) ? Number(v) : v || !optional ? v : undefined))
  const same = { ...typed, maxLength: max, readOnly, spellCheck: mono ? false : undefined, autoComplete: "off" }
  return (
    <Field {...p} hand={number ? anyAt(p.y.text!, p.at).hand : undefined}>
      {(aria) => (rows
        ? <textarea {...aria} {...same} rows={rows} className={"input" + (mono ? " font-mono text-small" : "")} />
        : <Input {...aria} {...same} list={list} className={"" + (mono ? " font-mono text-small" : "") + (readOnly ? " text-muted" : "")} />)}
    </Field>
  )
}

/** A whole number; empty, it is not written. of is what one is worth in the file: a percentage is a hundredth. */
export function NumberField({ min, max, of = 1, placeholder, ...p }: FieldProps & { min: number; max?: number; of?: number; placeholder?: string }) {
  const { value: v, hand } = numberAt(p.y.text!, p.at, of === 1)
  const value = v === undefined ? "" : String(+(v / of).toFixed(4)), n = Number(value)
  const [typed, setTyped] = useState(value)
  const bad = v !== undefined && (n < min || n > (max ?? n)) ? (max ? `From ${min} to ${max}.` : `At least ${min}.`) : undefined
  return (
    <Field {...p} bad={bad} hand={hand ?? (v !== undefined && Math.abs(n * of - v) > 1e-9 ? "It is " + v + ", which this field would shorten" : undefined)}>
      {(aria) => <Input {...aria} type="number" inputMode={of === 1 ? "numeric" : "decimal"} min={min} max={max} step={of === 1 ? 1 : "any"} placeholder={placeholder}
        value={typed === "" || Number(typed) === Number(value) ? typed : value}
        onChange={(e) => { const s = e.target.value; setTyped(s); p.y.set(p.at, s === "" ? undefined : of === 1 ? Math.trunc(Number(s)) : +(Number(s) * of).toFixed(4)) }} />}
    </Field>
  )
}

/** One of a few values. What the file holds stays on the list, though it is none of them. */
export function SelectField({ options, none, ...p }: FieldProps & { bad?: string; options: [value: string, label: string][]; /** says what an absent value means */ none?: string }) {
  const value = textOf(p.y.get(p.at))
  return (
    <Field {...p}>
      {(aria) => (
        <select {...aria} className="input" value={value} onChange={(e) => p.y.set(p.at, e.target.value || undefined)}>
          {(none !== undefined || !value) && <option value="">{none ?? "Choose"}</option>}
          {value && !options.some(([v]) => v === value) && <option value={value}>{value}</option>}
          {options.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
        </select>
      )}
    </Field>
  )
}

export function CheckField({ y, at, label, hint }: FieldProps) {
  const name = id(at), { value, hand } = yesAt(y.text!, at)
  if (hand || y.get(at) === BY_HAND) return <Field {...{ y, at, label, hand }}>{() => null}</Field>
  return (
    <div className="mt-3.5">
      <label className="flex items-center gap-2 text-small"><input id={name} type="checkbox" className="size-4" checked={!!value} aria-describedby={hint ? name + "-hint" : undefined} onChange={(e) => y.set(at, e.target.checked || undefined)} /> {label}</label>
      {hint && <p id={name + "-hint"} className="mt-1 text-small text-muted">{hint}</p>}
    </div>
  )
}

/** A list of plain lines, or of some of a few values. */
export function Lines({ y, at, label, add, hint, max, chars = 200, options }: { y: Yaml; at: Path; label: string; add: string; hint?: string; max: number; /** the most in one line of it */ chars?: number; options?: [string, string][] }) {
  const { w, focus } = useContext(Editing)
  const list = y.get(at), all = Array.isArray(list) ? list : []
  const remove = useRemove(y)
  return (
    <fieldset className="mt-4 min-w-0">
      <legend className="text-small font-semibold">{label}s</legend>
      {hint && <p className="text-small text-muted">{hint}</p>}
      {all.map((_, i) => {
        const p = { y, at: [...at, i], label: <span className="sr-only">{label} {i + 1}</span>, className: "mt-1.5! flex-1" }
        return (
          <Fragment key={i}><Undo y={y} list={at} i={i} />
          <div className="flex items-end gap-1.5">
            {options ? <SelectField {...p} options={options} /> : <TextField {...p} max={chars} rows={chars > 200 ? 2 : undefined} />}
            {!w.linked && <Button type="button" variant="plain" size="icon" aria-label={"Remove " + label.toLowerCase() + " " + (i + 1)} onClick={() => remove(at, i, label.toLowerCase() + " " + (i + 1))}><Trash2 aria-hidden /></Button>}
          </div></Fragment>
        )
      })}
      <Undo y={y} list={at} i={all.length} />
      {!w.linked && all.length < max && <Button type="button" variant="normal" size="sm" className="mt-2" onClick={() => { if (y.run((s) => addItem(s, at, ""), at)) focus(id([...at, all.length])) }}><Plus aria-hidden /> {add}</Button>}
    </fieldset>
  )
}

/** Moves or removes an item of a list, and keeps it open. */
export function ItemActions({ y, list, i, n, what, go, also }: { y: Yaml; list: Path; i: number; n: number; what: string; go: Go; also?: With }) {
  const remove = useRemove(y)
  // The file and the address change together: nobody types into the neighbour in between.
  const move = (to: number) => startTransition(() => { if (y.run((s) => moveItem(s, list, i, to), list)) go({ at: [...list, to].join("/") }) })
  return (
    <div className="mt-4 flex flex-wrap gap-1.5 border-t border-line pt-3">
      <Button variant="normal" size="sm" disabled={i === 0} onClick={() => move(i - 1)}><ArrowUp aria-hidden /> Move up</Button>
      <Button variant="normal" size="sm" disabled={i >= n - 1} onClick={() => move(i + 1)}><ArrowDown aria-hidden /> Move down</Button>
      <Button variant="danger" size="sm" className="sm:ml-auto" onClick={() => startTransition(() => { if (remove(list, i, what + " " + (i + 1), also)) go({ at: n > 1 ? [...list, Math.max(0, i - 1)].join("/") : "settings" }) })}><Trash2 aria-hidden /> Remove {what}</Button>
    </div>
  )
}

/** The buttons that move or remove one of several things in a unit. */
export function Small({ y, list, i, n, name }: { y: Yaml; list: Path; i: number; n: number; name: string }) {
  const { w } = useContext(Editing)
  const remove = useRemove(y)
  if (w.linked) return null
  return (
    <span className="flex gap-0.5">
      <Button type="button" variant="plain" size="icon-sm" aria-label={"Move " + name + " up"} disabled={i === 0} onClick={() => y.run((s) => moveItem(s, list, i, i - 1), list)}><ArrowUp aria-hidden /></Button>
      <Button type="button" variant="plain" size="icon-sm" aria-label={"Move " + name + " down"} disabled={i >= n - 1} onClick={() => y.run((s) => moveItem(s, list, i, i + 1), list)}><ArrowDown aria-hidden /></Button>
      <Button type="button" variant="plain" size="icon-sm" aria-label={"Remove " + name} onClick={() => remove(list, i, name)}><Trash2 aria-hidden /></Button>
    </span>
  )
}

/** What few need: a field here is open when Check leads to it. */
export function More({ children }: { children: ReactNode }) {
  return <details className="mt-3.5 text-small"><summary className="cursor-pointer font-semibold text-muted">More</summary>{children}</details>
}

/** The keys that are taken in a unit or one of its questions (in), or of the units: those a revision ever had, and those there now. */
export function takenIn(w: Work, inside: string, now: string[]) {
  return [...now, ...w.d.keys.filter((k) => k.startsWith(inside)).map((k) => k.slice(inside.length)).filter((k) => !k.includes("/"))]
}
/** The first free key of a stem and a number, from n on. */
export function nextKey(stem: string, n: number, taken: string[]) {
  while (taken.includes(stem + n)) n++
  return stem + n
}

/** A key from words: "Find your way!" is find-your-way, and find-your-way-2 when that is taken. */
export function keyFrom(words: string, taken: string[], fallback = "item") {
  const stem = plain(words).slice(0, 48).replace(/-+$/, "") || fallback
  let key = stem
  for (let n = 2; taken.includes(key); n++) key = stem + "-" + n
  return key
}
