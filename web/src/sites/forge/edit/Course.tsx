import { useQuery } from "@tanstack/react-query"
import { ArrowDown, ArrowUp, Plus, Trash2 } from "lucide-react"
import { Fragment, lazy, startTransition, Suspense, useContext, useDeferredValue, useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Blueprint, Forge, ProjectDetail, WrongAnswer } from "@/api/types"
import { Button, Input, Label, Note } from "@/components/ui"
import { KIND_WORD, plural } from "@/lib/course"
import { fileUrl, projectPath } from "@/lib/forge"
import { FormField } from "@/shared/Form"
import { FormWindow } from "@/components/Window"
import { Panel } from "../Panel"
import { designOf, shortName } from "./Design"
import { CheckField, Editing, ItemActions, keyFrom, Lines, More, nextKey, NumberField, SelectField, Small, takenIn, TextField, Undo, useIds, useRemove, type Yaml } from "./fields"
import { MarkdownEditor } from "./Markdown"
import { Banner } from "./upload"
import { rootOf, useText } from "./work"
import { addItem, BY_HAND, lineAt, moveItem, type Path, setAt, type Value } from "./yaml"

// The forms of a Course: its settings, and a unit of each kind.

const rows = (v: unknown) => (Array.isArray(v) ? v as unknown[] : [])
const str = (v: unknown, k: string) => { const x = v && typeof v === "object" ? (v as Record<string, unknown>)[k] : undefined; return typeof x === "string" ? x : "" }
const keysOf = (v: unknown) => rows(v).map((x) => str(x, "key"))

/** What a unit is. One without a kind is a page or a Range Unit, as course.yml began. */
export const unitKind = (u: unknown) => str(u, "kind") || (str(u, "page") ? "page" : "range")

/** An item's key, which stays once a release had it. */
function KeyField({ y, at, within = "" }: { y: Yaml; at: Path; within?: string }) {
  const { w } = useContext(Editing)
  // The key it had when it was saved: a new one is not in a release because someone types a name that is.
  const [first] = useState(String(y.get(at) ?? ""))
  const fixed = w.d.released.includes(within + first) && first === String(y.get(at) ?? "")
  return <TextField y={y} at={at} label="Key" mono readOnly={fixed} hint={fixed ? "It was in a release. People's results are kept by it, so it stays."
    : "Names it for good in people's results. You can change it until the first release has it."} />
}

export function CourseSettings({ y }: { y: Yaml }) {
  const { w } = useContext(Editing)
  const banner = rootOf(w.d) + "banner.png"
  return (
    <Panel id="item-title" title="Course settings" className="max-w-3xl">
      <TextField y={y} at={["title"]} label="Title" max={200} className="mt-0!" />
      <TextField y={y} at={["description"]} label="Description" rows={3} hint="What the Course teaches. Learners read it before they start." />
      <SelectField y={y} at={["style"]} label="What it is" none={y.get(["style"]) ? undefined : "Course"} options={[["course", "Course"], ["ctf", "CTF: points and a scoreboard"], ["exam", "Exam: a limited number of Submits"]]}
        hint="A CTF and an Exam count only what Range Units grade." />
      <Lines y={y} at={["objectives"]} label="Objective" add="Add an objective" max={12} hint="Optional: what a learner can do afterwards, one line each." />
      <Banner w={w} path={banner} url={w.d.files.some((f) => f.path === banner) ? fileUrl(w.d.project.id, w.d.project.revision, banner) : undefined} />
    </Panel>
  )
}

const KINDS: [string, string][] = [
  ["page", "Page: something to read"],
  ["knowledge_check", "Knowledge check: questions with feedback, not scored"],
  ["quiz", "Quiz: questions with a score to pass"],
  ["flashcards", "Flashcards: practice that comes again on later days"],
  ["range", "Range Unit: work on a Range that Guildhall grades"],
]

const question = (n = 1, taken: string[] = []): Value => ({ key: nextKey("q", n, taken), prompt: "", choices: [{ key: "a", text: "" }, { key: "b", text: "" }] })

/** A new unit, after the one that is open. Its key and its file are named after its title. */
export function NewUnit({ y, after, onClose }: { y: Yaml; after: number; onClose: () => void }) {
  const { w, go } = useContext(Editing)
  const add = ({ kind, title }: Record<string, string>) => startTransition(() => { // with its address, at once
    const root = rootOf(w.d), n = rows(y.get(["units"])).length
    const key = keyFrom(title, takenIn(w, "", keysOf(y.get(["units"]))), "unit")
    const file = keyFrom(key, [...w.d.files.map((f) => f.path), ...Object.keys(w.drafts)].map((p) => p.slice(root.length).replace(/\.md$/, ""))) + ".md"
    const unit = { page: { page: file }, knowledge_check: { questions: [question()] }, quiz: { pass_mark: 0.8, questions: [question()] }, flashcards: { cards: [{ key: "c1", front: "", back: "" }] }, range: { blueprint: "", instructions: file, checks: [] } }[kind]
    const done = y.run((s) => {
      const out = addItem(s, ["units"], { kind, key, title: title.trim(), ...unit })
      return after + 1 < n ? moveItem(out, ["units"], n, after + 1) : out
    }, ["units"])
    if (done && (kind === "page" || kind === "range")) w.set(root + file, kind === "page" ? "Write this page here.\n" : "Say what to do on the Range, step by step.\n")
    onClose()
    if (done) go({ at: "units/" + Math.min(n, after + 1) })
  })
  return (
    <FormWindow title="Add a unit" line="It comes after the unit that is open. You can move it." action="Add it" error={null} onCancel={onClose} onSubmit={add}>
      <Label htmlFor="kind" className="mt-3.5 mb-1.5 text-small font-semibold">What it is</Label>
      <select id="kind" name="kind" className="input">{KINDS.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</select>
      <FormField name="title" label="Title" autoComplete="off" hint="What learners see in the outline." />
    </FormWindow>
  )
}

const RULES: Record<string, [string, string][]> = {
  range: [["Passed", "They earn a passing score"], ["NotApplicable", "Optional practice"]],
  page: [["Completed", "They mark it as read"], ["NotApplicable", "Nothing: it is there to read"]],
  flashcards: [["Completed", "They see every card once"], ["NotApplicable", "Nothing: it is practice"]],
  knowledge_check: [["Completed", "They answer every question"], ["NotApplicable", "Nothing: it is practice"]],
  quiz: [["CompletedAndPassed", "They submit it and pass"], ["Passed", "They pass"], ["Completed", "They submit it"], ["CompletedOrPassed", "They submit it, or pass"], ["NotApplicable", "Nothing: it is practice"]],
}

/** The facts of a unit's settings in one line, for when they are folded away. */
function settingsLine(kind: string, u: unknown) {
  const v = u && typeof u === "object" ? u as Record<string, unknown> : {}
  const rule = RULES[kind]?.find(([k]) => k === v.move_on) ?? RULES[kind]?.[0]
  return [
    (kind === "quiz" || kind === "range") && Math.round(Number(v.pass_mark ?? 1) * 100) + "% to pass",
    kind === "range" && !!v.minutes && "about " + plural(Number(v.minutes), "minute"),
    rule && (rule[0] === "NotApplicable" ? (kind === "range" ? "optional practice" : "nothing to complete") : "done when t" + rule[1].slice(1)),
  ].filter(Boolean).join(", ")
}
// What is under a unit's settings: a problem in one of them opens them.
const SETTINGS = ["title", "key", "summary", "minutes", "pass_mark", "submits", "move_on", "sheet"]

export function UnitView({ y, i, n }: { y: Yaml; i: number; n: number }) {
  const { w, go } = useContext(Editing)
  const at: Path = ["units", i]
  const u = y.get(at)
  const kind = unitKind(u), title = str(u, "title"), root = rootOf(w.d)
  const written = u === BY_HAND, old = !str(u, "kind") && kind === "page"
  const file = str(u, kind === "page" ? "page" : "instructions")
  const problem = w.drafts[y.file] || w.drafts[root + file] ? undefined : w.d.problems.find((p) => p.field === "units/" + i || p.field?.startsWith("units/" + i + "/"))
  // Its page goes with it, unless another unit shows it.
  const page = useText(w, root + file)
  const own = typeof page.text === "string" && !rows(y.get(["units"])).some((o, k) => k !== i && (str(o, "page") === file || str(o, "instructions") === file))
  const media = rows(y.get([...at, "media"])).length
  const course = (y.get(["style"]) || "course") === "course"
  const rules = !old && (kind !== "range" || course || str(u, "move_on")) ? RULES[kind] : undefined
  const [open] = useState(!written && (!title.trim() || SETTINGS.includes(problem?.field?.split("/")[2] ?? "")))
  return (
    <div className="@container min-w-0">
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 [&>*]:min-w-0">
        {problem && <Note tone="bad"><p className="[overflow-wrap:anywhere]">{problem.message}</p>{problem.field?.split("/")[2] && <Button variant="normal" size="sm" className="mt-1.5" onClick={() => go({ at: problem.field })}>Go to it</Button>}</Note>}
        {written ? <Note tone="info">This unit is written by hand, with YAML that no form shows. <button type="button" className="font-semibold underline" onClick={() => go({ file: y.file })}>Change it in the file</button>.</Note>
          : kind === "page" ? <>
            <MarkdownEditor key={file} w={w} path={root + file} title={title} heading="What the learner reads" label="Page" />
            {media > 0 && <Note tone="info"><p>It also plays {plural(media, "recording")}, which {media > 1 ? "are" : "is"} set in the file.</p><Button variant="normal" size="sm" className="mt-1.5" onClick={() => go({ file: y.file, line: lineAt(y.text!, [...at, "media"]) })}>Open the file</Button></Note>}
          </> : kind === "range" ? <>
            <RangeDesign y={y} at={[...at, "blueprint"]} />
            {file ? <MarkdownEditor key={file} w={w} path={root + file} title={title} heading="Instructions, as the learner reads them" label="Instructions" />
              : <Panel id="text-title" title="Instructions"><Button variant="normal" size="sm" onClick={() => { const f = (str(u, "key") || "unit") + ".md"; if (y.set([...at, "instructions"], f) && !w.d.files.some((x) => x.path === root + f)) w.set(root + f, "") }}>Write instructions</Button></Panel>}
            <Checks y={y} at={at} />
            <Debrief y={y} at={[...at, "debrief"]} />
          </> : kind === "flashcards" ? <Cards y={y} at={[...at, "cards"]} /> : <Questions y={y} at={[...at, "questions"]} quiz={kind === "quiz"} within={str(u, "key") + "/"} />}
        <section className="panel" aria-labelledby="item-title">
          <details open={open}>
            <summary><h2 id="item-title" className="section-title inline">{(KIND_WORD[kind] ?? "Unit") + " settings"}</h2>{!written && <span className="ml-2 text-small text-muted">{settingsLine(kind, u)}</span>}</summary>
            {!written && <div className="grid gap-x-4 sm:grid-cols-2">
              <TextField y={y} at={[...at, "title"]} label="Title" max={200} />
              {kind === "range" && <RangeSettings y={y} at={at} />}
              {kind === "quiz" && <NumberField y={y} at={[...at, "pass_mark"]} label="Score to pass, in percent" min={1} max={100} of={0.01} />}
              {!old && kind === "page" && <CheckField y={y} at={[...at, "sheet"]} label="A cheat sheet" hint="Learners get buttons to copy it as text, download it and print it." />}
              {rules && <SelectField y={y} at={[...at, "move_on"]} label={kind === "range" ? "Course completion" : "It is done when"} options={kind === "range" && !course ? [] : rules.slice(1)} none={rules[0][1]} />}
              {!old && <KeyField y={y} at={[...at, "key"]} />}
            </div>}
            {!w.linked && <ItemActions y={y} list={["units"]} i={i} n={n} what="unit" go={go} also={own ? { files: () => [[root + file, page.text!, null]] } : undefined} />}
          </details>
        </section>
      </div>
    </div>
  )
}

const BOX = "min-w-0 rounded-md border border-line bg-control p-3"

function Questions({ y, at, quiz, within }: { y: Yaml; at: Path; quiz: boolean; within: string }) {
  const { w, focus } = useContext(Editing)
  const all = rows(y.get(at)), ids = useIds(keysOf(all))
  return (
    <Panel id="questions-title" title="Questions">
      <p className="mb-3 text-small text-muted">{quiz ? "Learners see their score, never which answer was right." : "Learners read the feedback after each answer, and nothing is scored."}</p>
      <ol className="grid gap-4" aria-label="Questions">
        {all.map((q, i) => (
          <Fragment key={ids[i]}><Undo y={y} list={at} i={i} as="li" />
          <li id={[...at, i].join("/")} tabIndex={-1} className={BOX}>
            {q === BY_HAND ? <p className="text-small">Question {i + 1} is written by hand: change it in the file.</p> : <OneQuestion y={y} at={[...at, i]} i={i} n={all.length} list={at} quiz={quiz} within={within + str(q, "key") + "/"} />}
          </li></Fragment>
        ))}
        <Undo y={y} list={at} i={all.length} as="li" />
      </ol>
      {!w.linked && all.length < 100 && <Button variant="normal" size="sm" className="mt-3" onClick={() => { if (y.run((s) => addItem(s, at, question(all.length + 1, takenIn(w, within, keysOf(all)))), at)) focus([...at, all.length].join("/")) }}><Plus aria-hidden /> Add a question</Button>}
    </Panel>
  )
}

/** The cards of a flashcard unit. */
function Cards({ y, at }: { y: Yaml; at: Path }) {
  const { w, focus } = useContext(Editing)
  const all = rows(y.get(at)), ids = useIds(keysOf(all))
  return (
    <Panel id="cards-title" title="Flashcards">
      <p className="mb-3 text-small text-muted">Learners turn each card and say whether they knew it. One they missed comes again the next day. Nothing is scored.</p>
      <ol className="grid gap-4" aria-label="Cards">
        {all.map((c, i) => (
          <Fragment key={ids[i]}><Undo y={y} list={at} i={i} as="li" />
          <li id={[...at, i].join("/")} tabIndex={-1} className={BOX}>
            {c === BY_HAND ? <p className="text-small">Card {i + 1} is written by hand: change it in the file.</p> : (
              <fieldset className="min-w-0">
                <legend className="sr-only">Card {i + 1}</legend>
                <div className="flex items-center justify-between"><b>Card {i + 1}</b>{!w.linked && <Small y={y} list={at} i={i} n={all.length} name={"card " + (i + 1)} />}</div>
                <div className="grid gap-x-3 sm:grid-cols-2">
                  <TextField y={y} at={[...at, i, "front"]} label="Front" rows={2} max={500} />
                  <TextField y={y} at={[...at, i, "back"]} label="Back" rows={2} max={1000} />
                </div>
              </fieldset>
            )}
          </li></Fragment>
        ))}
        <Undo y={y} list={at} i={all.length} as="li" />
      </ol>
      {!w.linked && all.length < 200 && <Button variant="normal" size="sm" className="mt-3" onClick={() => { if (y.run((s) => addItem(s, at, { key: nextKey("c", all.length + 1, keysOf(all)), front: "", back: "" }), at)) focus([...at, all.length, "front"].join("/")) }}><Plus aria-hidden /> Add a card</Button>}
    </Panel>
  )
}

const ANSWERS: [string, string][] = [["choice", "The learner picks one answer"], ["fill_in", "The learner types a short answer"], ["ordering", "The learner puts steps in order"]]

/** How a question is answered. What is written stays as far as the other kind takes it. */
function QuestionKind({ y, at, kind }: { y: Yaml; at: Path; kind: string }) {
  const id = [...at, "kind"].join("/")
  const change = (to: string) => y.run((s) => {
    const q = y.get(at) as Record<string, unknown>
    const steps = rows(q.choices), answers = rows(q.answers).map(String)
    const set = (k: string, v: Value | undefined) => { if (v !== undefined || q[k] !== undefined) s = setAt(s, [...at, k], v) }
    set("kind", to === "choice" ? undefined : to)
    set("answer", undefined)
    set("orders", undefined)
    if (to === "fill_in") {
      set("choices", undefined)
      set("answers", [str(steps.find((c) => str(c, "key") === q.answer), "text")])
    } else {
      set("answers", undefined)
      if (kind === "fill_in") set("choices", [{ key: "a", text: answers[0] ?? "" }, { key: "b", text: "" }])
      else if (to === "ordering") steps.forEach((c, k) => { if (str(c, "feedback")) s = setAt(s, [...at, "choices", k, "feedback"], undefined) })
      if (to === "choice") set("feedback", undefined)
    }
    return s
  }, at)
  return (
    <div className="mt-3">
      <Label htmlFor={id} className="mb-1.5 text-small font-semibold">How it is answered</Label>
      <select id={id} className="input" value={kind || "choice"} onChange={(e) => change(e.target.value)}>
        {!ANSWERS.some(([v]) => v === (kind || "choice")) && <option value={kind}>{kind}</option>}
        {ANSWERS.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
      </select>
    </div>
  )
}

/** The steps of an ordering, in the right order, and the other orders that are right too. */
function Steps({ y, at, name, within }: { y: Yaml; at: Path; name: string; within: string }) {
  const { w, focus } = useContext(Editing)
  const inner = [...at, "choices"], steps = rows(y.get(inner)), orders = rows(y.get([...at, "orders"])), ids = useIds(keysOf(steps))
  const remove = useRemove(y)
  const without = (key: string) => (s: string) => orders.reduce<string>((t, o, i) => setAt(t, [...at, "orders", i], keysIn(o).filter((k) => k !== key).join(", ")), s)
  return (
    <fieldset className="mt-4 min-w-0">
      <legend className="text-small font-semibold">Steps, in the right order</legend>
      <p className="text-small text-muted">Learners get them sorted by the alphabet, so leave out numbers and words that give the order away.</p>
      {steps.map((c, k) => (
        <Fragment key={ids[k]}><Undo y={y} list={inner} i={k} />
        <div data-item id={[...inner, k].join("/")} tabIndex={-1} className="flex min-w-0 items-end gap-1">
          <TextField y={y} at={[...inner, k, "text"]} label={<span className="sr-only">Step {k + 1} of {name}</span>} max={200} className="mt-1.5! flex-1" />
          {!w.linked && <>
            <Button type="button" variant="plain" size="icon" aria-label={`Move step ${k + 1} of ${name} up`} disabled={k === 0} onClick={() => y.run((s) => moveItem(s, inner, k, k - 1), inner)}><ArrowUp aria-hidden /></Button>
            <Button type="button" variant="plain" size="icon" aria-label={`Move step ${k + 1} of ${name} down`} disabled={k === steps.length - 1} onClick={() => y.run((s) => moveItem(s, inner, k, k + 1), inner)}><ArrowDown aria-hidden /></Button>
            <Button type="button" variant="plain" size="icon" aria-label={`Remove step ${k + 1} of ${name}`} disabled={steps.length <= 2} onClick={() => remove(inner, k, `step ${k + 1} of ${name}`, orders.length ? { edit: without(str(c, "key")), and: "its place in the other orders" } : {})}><Trash2 aria-hidden /></Button>
          </>}
        </div></Fragment>
      ))}
      <Undo y={y} list={inner} i={steps.length} />
      {orders.map((o, k) => <OtherOrder key={k} y={y} at={[...at, "orders", k]} order={keysIn(o)} steps={keysOf(steps)} n={k + 1} onRemove={() => remove([...at, "orders"], k, `order ${k + 1} of ${name}`)} />)}
      <Undo y={y} list={[...at, "orders"]} />
      {!w.linked && <div className="mt-2 flex flex-wrap gap-2">
        {steps.length < 12 && <Button type="button" variant="normal" size="sm" onClick={() => {
          const taken = takenIn(w, within, keysOf(steps)), key = [..."abcdefghijklmnopqrstuvwxyz"].find((k) => !taken.includes(k)) ?? nextKey("s", 2, taken)
          if (y.run((s) => addItem(s, inner, { key, text: "" }), inner)) focus([...inner, steps.length].join("/"))
        }}><Plus aria-hidden /> Add a step</Button>}
        {orders.length < 20 && steps.length > 1 && <Button type="button" variant="normal" size="sm" onClick={() => { if (y.run((s) => addItem(s, [...at, "orders"], keysOf(steps).toReversed().join(", ")), [...at, "orders"])) focus([...at, "orders", orders.length].join("/")) }}><Plus aria-hidden /> Add another right order</Button>}
      </div>}
    </fieldset>
  )
}

const keysIn = (order: unknown) => String(order ?? "").split(",").map((k) => k.trim()).filter(Boolean)

/** One more right order, by the numbers of the steps above. */
function OtherOrder({ y, at, order, steps, n, onRemove }: { y: Yaml; at: Path; order: string[]; steps: string[]; n: number; onRemove: () => void }) {
  const { w } = useContext(Editing)
  const id = at.join("/"), now = order.map((k) => steps.indexOf(k) + 1 || "?").join(", ")
  const [typed, setTyped] = useState<string>()
  const read = (s: string) => { const p = s.split(/[\s,]+/).filter(Boolean).map((x) => steps[Number(x) - 1]); return p.length === steps.length && p.every(Boolean) && new Set(p).size === p.length ? p : undefined }
  const bad = typed !== undefined ? !read(typed) : !read(now)
  return (
    <div className="mt-3">
      <Label htmlFor={id} className="mb-1.5 text-small font-semibold">Also right: order {n}</Label>
      <div className="flex items-center gap-1.5">
        <Input id={id} className="flex-1 font-mono" value={typed ?? now} readOnly={w.linked} autoComplete="off" inputMode="numeric" aria-invalid={bad || undefined} aria-describedby={id + "-hint"}
          onChange={(e) => { setTyped(e.target.value); const p = read(e.target.value); if (p) y.set(at, p.join(", ")) }} onBlur={() => { if (!bad) setTyped(undefined) }} />
        {!w.linked && <Button type="button" variant="plain" size="icon" aria-label={`Remove order ${n}`} onClick={onRemove}><Trash2 aria-hidden /></Button>}
      </div>
      <p id={id + "-hint"} className={"mt-1 text-small " + (bad ? "text-gold" : "text-muted")}>{bad ? "Name each step above once, by its number." : "The numbers of the steps above, in this other order."}</p>
    </div>
  )
}

/** What people answered wrongly in the releases so far, to find a right answer that was missed. */
function WrongAnswers({ y, at, within }: { y: Yaml; at: Path; within: string }) {
  const { w } = useContext(Editing)
  const id = w.d.project.id, mine = within.replace(/\/$/, "")
  const q = useQuery({ queryKey: ["forge", "answers", id], queryFn: () => api<WrongAnswer[]>(`/api/forge/projects/${id}/answers`), enabled: w.d.released.includes(mine) })
  const list = (q.data ?? []).filter((a) => a.unit + "/" + a.question === mine)
  if (!list.length) return null
  const steps = rows(y.get([...at, "choices"])), typed = str(y.get(at), "kind") === "fill_in"
  const text = (r: string) => (typed ? r : r.split(",").map((k) => str(steps.find((c) => str(c, "key") === k), "text") || k).join(", then "))
  const has = rows(y.get([...at, "answers"])).map((a) => String(a).trim().replace(/\s+/g, " ").toLowerCase())
  return (
    <details className="mt-3 text-small">
      <summary className="cursor-pointer font-semibold">Wrong answers that people gave</summary>
      <ul className="mt-1.5 grid gap-1">
        {list.map((a) => (
          <li key={a.response} className="flex flex-wrap items-center gap-2 border-t border-line pt-1">
            <span className={"min-w-0 flex-1 [overflow-wrap:anywhere]" + (typed ? " font-mono" : "")}>{text(a.response)}</span>
            <span className="text-muted">{a.people === 1 ? "1 person" : a.people + " people"}</span>
            {typed && !w.linked && has.length < 20 && (has.includes(a.response) ? <span className="text-green">Accepted now</span>
              : <Button type="button" variant="normal" size="sm" onClick={() => y.run((s) => addItem(s, [...at, "answers"], a.response), [...at, "answers"])}>Accept it<span className="sr-only">: {a.response}</span></Button>)}
          </li>
        ))}
      </ul>
    </details>
  )
}

function OneQuestion({ y, at, i, n, list, quiz, within }: { y: Yaml; at: Path; i: number; n: number; list: Path; quiz: boolean; within: string }) {
  const { w, focus } = useContext(Editing)
  const inner = [...at, "choices"], choices = rows(y.get(inner)), answer = str(y.get(at), "answer")
  const name = "question " + (i + 1), ids = useIds(keysOf(choices))
  const remove = useRemove(y)
  const kind = str(y.get(at), "kind") === "choice" ? "" : str(y.get(at), "kind")
  return (
    <fieldset className="min-w-0">
      <legend className="sr-only">Question {i + 1}</legend>
      <div className="flex items-center gap-2"><h3 className="min-w-0 flex-1 text-body font-bold">Question {i + 1}</h3><Small y={y} list={list} i={i} n={n} name={name} /></div>
      <TextField y={y} at={[...at, "prompt"]} label="Question" rows={2} max={2000} className="mt-2!" />
      <QuestionKind y={y} at={at} kind={kind} />
      {kind === "" ? <><div role="radiogroup" id={[...at, "answer"].join("/")} tabIndex={-1} aria-label={"Right answer to " + name} className="mt-3 grid gap-3">
        {choices.map((c, k) => (
          <Fragment key={ids[k]}><Undo y={y} list={inner} i={k} />
          <div data-item id={[...inner, k].join("/")} tabIndex={-1} className="min-w-0 border-t border-line pt-2">
            <div className="flex items-center gap-2">
              <label className="flex min-w-0 flex-1 items-center gap-2 text-small"><input type="radio" name={at.join("/")} className="size-4" checked={!!answer && str(c, "key") === answer} onChange={() => y.set([...at, "answer"], str(c, "key"))} /> Answer {k + 1} is right</label>
              <Button type="button" variant="plain" size="icon-sm" aria-label={"Remove answer " + (k + 1) + " of " + name} disabled={choices.length <= 2} onClick={() => remove(inner, k, "answer " + (k + 1) + " of " + name, answer && str(c, "key") === answer ? { edit: (s) => setAt(s, [...at, "answer"], undefined), and: "its mark as the right one" } : {})}><Trash2 aria-hidden /></Button>
            </div>
            <div className="grid min-w-0 gap-x-3 gap-y-2 sm:grid-cols-2">
              <TextField y={y} at={[...inner, k, "text"]} label={"Answer " + (k + 1)} max={200} className="mt-1!" />
              <TextField y={y} at={[...inner, k, "feedback"]} label={<>Feedback{quiz && " (optional)"}<span className="sr-only"> to answer {k + 1}</span></>} rows={2} max={2000} optional className="mt-1!" />
            </div>
          </div></Fragment>
        ))}
        <Undo y={y} list={inner} i={choices.length} />
      </div>
      {!choices.some((c) => c === BY_HAND || (answer && str(c, "key") === answer)) && <p className="mt-2.5 text-small text-gold">No answer is marked as right yet.</p>}
      </> : kind === "fill_in" ? (
        <Lines y={y} at={[...at, "answers"]} label="Right answer" add="Add another right answer" max={20} hint="Any of them is right. Capital letters do not count, nor how many spaces stand together or at the ends." />
      ) : <Steps y={y} at={at} name={name} within={within} />}
      {kind !== "" && <TextField y={y} at={[...at, "feedback"]} label={"Feedback" + (quiz ? " (optional)" : "")} rows={2} max={2000} optional hint={quiz ? "A quiz never shows it: it is there for when you make this practice." : "Shown after each answer, right or wrong."} />}
      <div className="mt-2.5 flex flex-wrap items-end gap-3">
        {kind === "" && !w.linked && choices.length < 12 && <Button type="button" variant="normal" size="sm" onClick={() => {
          const taken = takenIn(w, within, [...keysOf(choices), answer]), key = [..."abcdefghijklmnopqrstuvwxyz"].find((k) => !taken.includes(k)) ?? nextKey("a", 2, taken)
          if (y.run((s) => addItem(s, inner, { key, text: "" }), inner)) focus([...inner, choices.length].join("/"))
        }}><Plus aria-hidden /> Add an answer</Button>}
        {quiz && <NumberField y={y} at={[...at, "weight"]} label="Counts" min={1} max={100} placeholder="1" className="mt-0! w-20" />}
      </div>
      <WrongAnswers y={y} at={at} within={within} />
    </fieldset>
  )
}

/** The Range designs a Range Unit may run on: the published ones, and those still being made. */
function useDesigns() {
  const live = useQuery({ queryKey: ["blueprints"], queryFn: () => api<Blueprint[]>("/api/blueprints") })
  const forge = useQuery({ queryKey: ["forge"], queryFn: () => api<Forge>("/api/forge") })
  const approved = (live.data ?? []).filter((b) => b.status === "approved")
  return { approved, drafts: (forge.data?.projects ?? []).filter((p) => p.kind === "design" && !approved.some((b) => b.slug === p.slug)) }
}

/** The VMs a Check of this Range Unit may name, of the published Range design or of the newest draft of one that is not. */
function useVMs(slug: string) {
  const { approved, drafts } = useDesigns()
  const b = approved.find((b) => b.slug === slug), draft = drafts.find((p) => p.slug === slug)
  const q = useQuery({
    queryKey: ["forge", "vms", draft?.id, draft?.revision], enabled: !!draft && !b,
    queryFn: async () => designOf(await api<ProjectDetail>("/api/forge/projects/" + draft!.id)),
  })
  return (b?.vms ?? q.data ?? []).filter((v) => !v.router)
}

/** What a Range Unit runs on comes first: its Checks name the VMs of it. */
function RangeDesign({ y, at }: { y: Yaml; at: Path }) {
  const { w } = useContext(Editing)
  const { approved, drafts } = useDesigns()
  const draft = drafts.find((p) => p.slug === y.get(at))
  return (
    <Panel id="design-title" title="Range">
      <SelectField y={y} at={at} label="Range design" className="mt-0!" options={[...approved.map((b): [string, string] => [b.slug, b.name]), ...drafts.map((p): [string, string] => [p.slug, p.title + " (not published yet)"])]} hint="The VMs that a learner gets, and that the Checks look at." />
      {draft && <Note tone="info" className="mt-2">Two approvals are needed: <Link to={projectPath(draft.id)} className="font-semibold underline">{draft.title}</Link> first, then this Course. Until the Range design is published, this Course cannot go to review.</Note>}
      {!w.linked && !approved.length && !drafts.length && <p className="mt-2 text-small text-muted">There is no Range design yet: make one under <Link to="/forge/ranges" className="font-semibold underline">Ranges</Link>.</p>}
    </Panel>
  )
}

function RangeSettings({ y, at }: { y: Yaml; at: Path }) {
  return (
    <>
      <TextField y={y} at={[...at, "summary"]} label="Summary" rows={2} max={200} optional hint="One line on what the learner does, shown before launch." />
      <NumberField y={y} at={[...at, "minutes"]} label="Minutes it takes" min={0} max={1440} />
      <NumberField y={y} at={[...at, "pass_mark"]} label="Points to pass, in percent" min={1} max={100} of={0.01} placeholder="100" />
      {(y.get(["style"]) === "exam" || y.get([...at, "submits"]) !== undefined) && <NumberField y={y} at={[...at, "submits"]} label="Submits they have" min={1} max={100} placeholder="1" />}
    </>
  )
}

const CourseMarkdown = lazy(() => import("@/shared/CourseMarkdown").then((m) => ({ default: m.CourseMarkdown })))

/** A passing Attempt unlocks this explanation even after the Range is gone. */
function Debrief({ y, at }: { y: Yaml; at: Path }) {
  const text = useDeferredValue(String(y.get(at) ?? ""))
  if (y.get(["style"]) === "exam") return null
  return (
    <Panel id="debrief-title" title="Debrief">
      <TextField y={y} at={at} label="What the learner reads once they passed (optional)" rows={5} max={8000} optional hint="Why it worked, what a defender would have seen, what to try next on the Range. Markdown, without images." />
      {text.trim() && <Suspense><div className="mt-3 rounded-md border border-line bg-control p-3" role="region" aria-label="The debrief, as the learner reads it"><CourseMarkdown courseId={0} path="course.yml" text={text} /></div></Suspense>}
    </Panel>
  )
}

const CHECKS: Record<string, [string, string]> = {
  flag: ["The learner types an answer", "It passes when what they type is the answer."],
  seeded_flag: ["The learner finds a secret on a VM", "Guildhall writes a new secret into the file on each Range, and the learner types it."],
  state: ["A command on a VM shows it", "Guildhall runs the command. It passes when the output is the one below, or without one when the command succeeds."],
  events: ["A VM's log shows it", "Guildhall searches the log from the launch on. It passes when an entry matches."],
}
// What each kind has of its own: the others go when the kind changes.
const OWN: Record<string, string[]> = { flag: ["answer"], seeded_flag: ["vm", "path"], state: ["vm", "command", "output"], events: ["vm", "source", "event_id", "pattern"] }

function Checks({ y, at: unit }: { y: Yaml; at: Path }) {
  const { w, focus } = useContext(Editing)
  const at = [...unit, "checks"], all = rows(y.get(at)), ids = useIds(keysOf(all))
  const vms = useVMs(String(y.get([...unit, "blueprint"]) ?? ""))
  const key = String(y.get([...unit, "key"]) ?? "")
  const domain = [...unit, "require_domain"]
  const members = vms.filter((v) => v.windows && v.domainRole === "member" && v.domain)
  const course = (y.get(["style"]) || "course") === "course"
  return (
    <Panel id="checks-title" title="Checks">
      <p className="mb-3 text-small text-muted">What Guildhall grades when the learner submits. A Check has to fail on the untouched Range, or it proves nothing: a test run tells.</p>
      {(!!y.get(domain) || (course && members.length > 0)) && (
        <SelectField y={y} at={domain} label="Domain connection before Submit" none="No domain check"
          options={members.map((v) => [v.name, shortName(v.name) + " · " + v.domain])}
          className="mb-4"
          hint="Choose a Windows member with a state Check in this unit. If Guildhall cannot confirm its domain connection, the learner can retry without using a Submit." />
      )}
      <ol className="grid gap-4" aria-label="Checks">
        {all.map((c, i) => <Fragment key={ids[i]}><Undo y={y} list={at} i={i} as="li" /><li id={[...at, i].join("/")} tabIndex={-1} className={BOX}>{c === BY_HAND ? <p className="text-small">Check {i + 1} is written by hand: change it in the file.</p> : <OneCheck y={y} at={[...at, i]} i={i} n={all.length} list={at} vms={vms} within={key + "/"} />}</li></Fragment>)}
        <Undo y={y} list={at} i={all.length} as="li" />
      </ol>
      {!w.linked && <Button variant="normal" size="sm" className="mt-3" onClick={() => { if (y.run((s) => addItem(s, at, { key: nextKey("check-", all.length + 1, takenIn(w, key + "/", keysOf(all))), kind: "flag", description: "", points: 10, answer: "" }), at)) focus([...at, all.length].join("/")) }}><Plus aria-hidden /> Add a Check</Button>}
    </Panel>
  )
}

function OneCheck({ y, at, i, n, list, vms, within }: { y: Yaml; at: Path; i: number; n: number; list: Path; vms: { name: string; template: string; windows?: boolean }[]; within: string }) {
  const kind = String(y.get([...at, "kind"]) ?? "")
  const vm = vms.find((v) => v.name === y.get([...at, "vm"]))
  const id = [...at, "kind"].join("/")
  const change = (to: string) => y.run((s) => {
    s = setAt(s, [...at, "kind"], to)
    for (const f of OWN[kind] ?? []) if (!OWN[to].includes(f) && y.get([...at, f]) !== undefined) s = setAt(s, [...at, f], undefined)
    for (const f of OWN[to]) if (y.get([...at, f]) === undefined && f !== "output" && f !== "event_id") s = setAt(s, [...at, f], f === "vm" && vms.length === 1 ? vms[0].name : "")
    return s
  }, at)
  const sources: [string, string][] = vm?.windows ? [["sysmon", "Sysmon"], ["security", "Security"], ["powershell", "PowerShell"]] : [["auditd", "auditd"], ["journal", "journal"]]
  return (
    <fieldset className="min-w-0">
      <legend className="sr-only">Check {i + 1}</legend>
      <div className="flex items-center gap-2"><h3 className="min-w-0 flex-1 text-body font-bold">Check {i + 1}</h3><Small y={y} list={list} i={i} n={n} name={"Check " + (i + 1)} /></div>
        <div className="mt-2">
          <Label htmlFor={id} className="mb-1.5 text-small font-semibold">How it is graded</Label>
          <select id={id} className="input" value={kind} aria-describedby={id + "-hint"} onChange={(e) => change(e.target.value)}>
            {!CHECKS[kind] && <option value={kind}>{kind || "Choose"}</option>}
            {Object.entries(CHECKS).map(([v, [l]]) => <option key={v} value={v}>{l}</option>)}
          </select>
          <p id={id + "-hint"} className="mt-1 text-small text-muted">{CHECKS[kind]?.[1]}</p>
        </div>
      <TextField y={y} at={[...at, "description"]} label="What the learner has to do" rows={2} hint="The learner reads it." />
      {OWN[kind]?.includes("vm") && <SelectField y={y} at={[...at, "vm"]} label="VM" options={vms.map((v) => [v.name, shortName(v.name) + ", " + v.template])} bad={vms.length && !vm && y.get([...at, "vm"]) ? "The Range design has no VM of this name." : undefined} hint={vms.length ? undefined : "Choose the Range design first: its VMs are offered here."} />}
      {kind === "flag" && <TextField y={y} at={[...at, "answer"]} label="Right answer" mono />}
      {kind === "seeded_flag" && <TextField y={y} at={[...at, "path"]} label="File that holds the secret" mono hint={vm?.windows ? "A whole path, such as C:\\flag.txt." : "A whole path, such as /root/flag.txt. Every account of the VM can read the file, unless its folder keeps them out as /root does."} />}
      {kind === "state" && <>
        <TextField y={y} at={[...at, "command"]} label="Command" rows={2} mono hint={vm?.windows ? "Guildhall runs it in PowerShell." : "Guildhall runs it over SSH: put sudo before what needs root."} />
        <TextField y={y} at={[...at, "output"]} label="Output (optional)" rows={2} mono optional hint="What the command has to print, spaces at the ends left out." />
      </>}
      {kind === "events" && <>
        <div className="grid gap-x-4 sm:grid-cols-2">
          <SelectField y={y} at={[...at, "source"]} label="Log" options={sources} />
          {(vm?.windows || y.get([...at, "event_id"]) !== undefined) && <NumberField y={y} at={[...at, "event_id"]} label="Event ID (optional)" min={1} max={65535} />}
        </div>
        <TextField y={y} at={[...at, "pattern"]} label="Pattern" mono max={1000} hint="A regular expression that an entry has to match." />
      </>}
      <div className="grid gap-x-4 sm:grid-cols-2">
        <NumberField y={y} at={[...at, "points"]} label="Points" min={1} />
        {((kind !== "flag" && kind !== "seeded_flag") || y.get([...at, "expect"]) !== undefined) && <SelectField y={y} at={[...at, "expect"]} label="It passes when" none="It matches" options={[["no_match", "It does not match: this must not happen"]]} />}
      </div>
      <Lines y={y} at={[...at, "hints"]} label="Hint" add="Add a hint" max={5} chars={500} hint="Optional: a learner opens them one at a time once a Submit did not pass the Check. From the general to the exact." />
      <CheckField y={y} at={[...at, "required"]} label="Required to pass, whatever the score is" />
      <More><KeyField y={y} at={[...at, "key"]} within={within} /></More>
    </fieldset>
  )
}
