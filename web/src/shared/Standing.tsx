import { ArrowRight, Check, Lock } from "lucide-react"
import { lazy, type ReactNode, Suspense } from "react"
import { Link } from "react-router"
import type { BookItem, Pipeline, PipelineStep, RoleWay, Signature, Standing } from "@/api/types"
import { Avatar, Badge, Bar, nameOf, Note, type Tone } from "@/components/ui"
import { courseHref, plural } from "@/lib/course"
import { day } from "@/lib/format"
import { inBrief } from "@/lib/roles"
import { KindSign } from "./Outline"
import type { Stop } from "./PathMap"
import { useWay, Way } from "./WayView"

// The way through a Work Role or a certification, wherever it shows: the steps, the training and the Skillbook. Learn shows
// it to the person, and Org to whoever trains them.

const Preview = lazy(() => import("./ReportEditor").then((m) => ({ default: m.ReportPreview })))
/** What somebody wrote, such as a line item of a Skillbook. Until what draws Markdown is there it shows as it was written. */
export const Words = ({ text }: { text: string }) => <Suspense fallback={<p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{text}</p>}><Preview text={text} /></Suspense>

/** Each stage of the way, with its color and word. */
export const STAGE: Record<string, [Tone, string]> = {
  role: ["info", "Has it"], training: ["warn", "In training"], qualified: ["ok", "Qualified"], signing: ["warn", "Skillbook open"], submitted: ["warn", "With an Owner"], certified: ["ok", "Certified"],
}

/** How far somebody is, as a word. */
export function StageBadge({ s, returned }: { s: Standing; returned?: boolean }) {
  const [tone, word] = STAGE[s.stage] ?? ["dim", s.stage]
  return <><Badge tone={tone}>{s.stage === "certified" && <Check aria-hidden />}{word}</Badge>{returned && <Badge tone="warn">Sent back</Badge>}{s.skillbook === "requested" && <Badge tone="warn">Asks for the Skillbook</Badge>}</>
}

/** How far somebody is, as a word, a bar and the numbers behind it. */
export function HowFar({ s, returned, of }: { s: Standing; returned?: boolean; of: string }) {
  const book = s.stage === "signing" || s.stage === "submitted"
  const [value, max] = book ? [s.signed, s.items] : s.stage === "training" ? [s.done, s.steps] : [0, 0]
  const since = s.certifiedAt ?? (s.stage === "qualified" ? s.qualifiedAt : undefined)
  return (
    <span className="grid min-w-36 gap-1.5">
      <span className="flex flex-wrap items-center gap-1.5"><StageBadge s={s} returned={returned} />{since && <span className="text-small text-muted">{day(since)}</span>}</span>
      {max > 0 && <><Bar label={`${book ? "Signed" : "Training done"}: ${of}`} value={value} max={max} /><span className="text-small text-muted">{book ? `${value} of ${max} signed` : `${value} of ${plural(max, "step")} done`}</span></>}
    </span>
  )
}

type Step = { name: string; says: string; state?: "done" | "here" }

/** What the way through a Work Role is made of. person: with how far somebody is on it. */
export function stepsOf(p: Pipeline, items: number, s?: Standing): Step[] {
  const courses = p.steps.filter((x) => x.kind === "course").length, runs = p.steps.length - courses, asks = p.steps.length > 0 || p.hidden
  const training = [courses && plural(courses, "Course"), runs && plural(runs, "Simulation")].filter(Boolean).join(", ") || "Nothing to do now"
  const book = !s || s.skillbook === "closed" || s.skillbook === "requested" ? "" : s.skillbook
  const out: (Step | false)[] = [
    asks && { name: "Training", says: s && s.steps ? `${s.done} of ${s.steps} done` : training, state: !s ? undefined : s.qualifiedAt || s.steps > 0 && s.done === s.steps ? "done" : s.stage === "training" ? "here" : undefined },
    (asks || !!s?.qualifiedAt) && { name: "Qualified", says: s?.qualifiedAt ? day(s.qualifiedAt) : "Works with supervision", state: s?.qualifiedAt ? "done" : undefined },
    items > 0 && { name: "Skillbook", says: book ? `${s!.signed} of ${items} signed` : plural(items, "line item"), state: book === "open" || s?.stage === "qualified" ? "here" : book ? "done" : undefined },
    items > 0 && { name: "Submitted", says: "An Owner decides", state: book === "submitted" ? "here" : book === "certified" ? "done" : undefined },
    (items > 0 || !!s?.certifiedAt) && { name: "Certified", says: s?.certifiedAt ? day(s.certifiedAt) : "Works alone", state: book === "certified" ? "done" : undefined },
  ]
  return out.filter((x) => !!x)
}

/** The steps of the way side by side, each with an arrow to the next. On a phone they are short, one under the other's end. */
export function Steps({ steps, label }: { steps: Step[]; label: string }) {
  if (!steps.length) return null
  return (
    <ol aria-label={label} className="flex flex-wrap items-stretch gap-x-2 gap-y-2.5 md:flex-nowrap">
      {steps.map((x, i) => (
        <li key={x.name} aria-current={x.state === "here" ? "step" : undefined} className="flex min-w-0 items-center gap-2 md:flex-1">
          <span className={`grid h-full min-w-0 flex-1 content-start gap-0.5 rounded-md border px-3 py-2 ${x.state === "here" ? "border-accent bg-active" : x.state === "done" ? "border-green bg-control" : "border-line bg-control"}`}>
            <b className="flex items-center gap-1.5">{x.state === "done" && <Check className="size-4 flex-none text-green" aria-label="Done" />}{x.name}</b>
            <span className="text-small text-muted max-md:hidden">{x.says}</span>
          </span>
          {i < steps.length - 1 && <ArrowRight className="size-4 flex-none text-muted" aria-hidden />}
        </li>
      ))}
    </ol>
  )
}

const KINDS: Record<string, string> = { course: "Course", simulation: "Simulation" }
const titleOf = (x: PipelineStep) => x.title || "A Course you may not see"
const passed = (x: PipelineStep) => x.status === "passed"

/** What the training asks, as a list or drawn as a path. person: whose it is, with how far they are. you: it is their own, so
 * each Course opens. over: nothing of it is next, as they are certified. total: how many people have the role, beside how many of them did each step. */
export function Training({ p, person, you, over, total = 0 }: { p: Pipeline; person?: boolean; you?: boolean; over?: boolean; total?: number }) {
  const [path, choice] = useWay()
  const here = person && !over ? p.steps.find((x) => !passed(x) && !x.blocked) : undefined
  const to = (x: PipelineStep) => (you && x.slug && !x.blocked ? courseHref(x.slug) : undefined)
  const says = (x: PipelineStep) => (person ? { passed: x.at ? `Done ${day(x.at)}` : "Done", in_progress: x.kind === "simulation" ? "Took part, waits for approval" : "In progress" }[x.status ?? ""] ?? "Not begun" : KINDS[x.kind])
  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center gap-2">
        <p className="min-w-0 flex-1 text-small text-muted">{p.path ? <>The Path <b className="text-ink">{p.path}</b>{p.steps.some((x) => x.kind === "simulation") && " and Simulations"}, in any order.</> : p.steps.length > 0 && "In any order."}</p>
        {p.steps.length > 1 && choice}
      </div>
      {p.hidden && <Note tone="warn">Its Path is hidden now, so nobody can finish the training. Whoever is Qualified stays so.</Note>}
      {path && p.steps.length > 1 ? <Way label="The training, step by step" stops={p.steps.map((x, i): Stop => ({ key: String(i), title: titleOf(x), says: x.blocked && !passed(x) ? "Nobody new can do it now" : says(x), kind: x.kind, to: to(x), state: passed(x) ? "done" : x.blocked ? "locked" : x === here ? "here" : "open" }))} />
        : p.steps.length > 0 && <ol className="rows" aria-label="The training">{p.steps.map((x, i) => (
          <li key={i} className="way" aria-current={x === here ? "step" : undefined}>
            <KindSign kind={x.kind} />
            <span className="min-w-0 flex-[1_1_12rem] [overflow-wrap:anywhere]">
              {to(x) ? <Link to={to(x)!} className="name hover:text-accent">{titleOf(x)}</Link> : <b className={x.title ? "name" : "text-muted"}>{titleOf(x)}</b>}
              <span className="block text-small text-muted">{KINDS[x.kind]}{you && x.runs?.[0] && !passed(x) && <>. <Link className="underline" to={`/simulations/${x.runs[0].id}`}>{x.runs[0].name}</Link></>}</span>
              {x.blocked && !passed(x) && <span className="mt-0.5 flex items-start gap-1.5 text-small text-gold"><Lock className="mt-0.5 size-3.5 flex-none" aria-hidden /><span>Nobody new can do it now. {x.blocked}</span></span>}
            </span>
            {person ? <Badge tone={passed(x) ? "ok" : x.status === "in_progress" ? "warn" : "dim"}>{passed(x) && <Check aria-hidden />}{says(x)}</Badge>
              : total > 0 && <span className="grid w-36 gap-1 text-small text-muted"><Bar label={`Done by: ${titleOf(x)}`} value={x.has?.length ?? 0} max={total} />{x.has?.length ?? 0} of {total} did it</span>}
          </li>
        ))}</ol>}
    </div>
  )
}

/** Line items with the section each begins, and its number. */
export function inSections<T extends { section: string }>(items: T[]) {
  const out: { section: string; items: [T, number][] }[] = []
  items.forEach((x, i) => { if (!out.length || out.at(-1)!.section !== x.section) out.push({ section: x.section, items: [] }); out.at(-1)!.items.push([x, i + 1]) })
  return out
}

/** The line items of a Skillbook under their sections. row: one item, with its number. */
export function Sections<T extends { section: string; id: number }>({ items, row, after }: { items: T[]; row: (x: T, n: number) => ReactNode; after?: (section: string) => ReactNode }) {
  return (
    <div className="grid gap-5">
      {inSections(items).map(({ section, items }, i) => (
        <section key={`${section} ${i}`} aria-label={section || "Line items"} className="grid gap-2.5">
          {(section || after) && <div className="flex flex-wrap items-center gap-2"><h3 className="part min-w-0 flex-1 [overflow-wrap:anywhere]">{section || "Without a section"}</h3>{after?.(section)}</div>}
          <ol className="rows">{items.map(([x, n]) => <li key={x.id} className="way items-start">{row(x, n)}</li>)}</ol>
        </section>
      ))}
    </div>
  )
}

/** What a line item asks to be shown: its words, or a Simulation. */
export function Asks({ x }: { x: Pick<BookItem, "text" | "scenario"> }) {
  return (
    <div className="grid min-w-0 gap-1">
      {x.scenario && <span className="flex flex-wrap items-center gap-2"><Badge tone="info">Simulation</Badge><b>{x.scenario}</b></span>}
      {x.text && <Words text={x.text} />}
    </div>
  )
}

/** Who signed a line item, when, and on what. run: where the Simulation opens. */
export function SignedBy({ s, run }: { s: Signature; run?: (id: number) => string }) {
  const who = s.byEmail ? nameOf(s.byEmail, s.byName) : "somebody who is gone"
  return (
    <span className="flex min-w-0 items-start gap-2 text-small text-muted">
      {s.byEmail && <Avatar email={s.byEmail} avatar={s.byAvatar} size={22} />}
      <span className="min-w-0 [overflow-wrap:anywhere]">
        {s.withdrawnAt ? <><s>Signed by {who}, {day(s.at)}</s>. Withdrawn{s.withdrawnEmail && ` by ${nameOf(s.withdrawnEmail, s.withdrawnName)}`}, {day(s.withdrawnAt)}: “{s.reason}”</> : <>Signed by <span className="text-ink">{who}</span>, {day(s.at)}</>}
        {s.simulationId ? <>, on {run ? <Link className="underline" to={run(s.simulationId)}>{s.simulation}</Link> : s.simulation}</> : null}
        {s.note && <span className="block">“{s.note}”</span>}
      </span>
    </span>
  )
}

/** What the person, or whoever trains them, does next on the way, in a sentence. */
export function nextOf(w: RoleWay) {
  const s = w.standing, step = w.pipeline.steps.find((x) => !passed(x) && !x.blocked), item = w.items.find((x) => !x.signature)
  if (s.stage === "training") return step ? `Next: ${titleOf(step)}` : "Nothing can be done now"
  if (s.stage === "signing") return item ? `Next to show: ${inBrief(item.text) || item.scenario}` : "Everything is signed"
  return ""
}
