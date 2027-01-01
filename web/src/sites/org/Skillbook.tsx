import { useMutation, useQuery } from "@tanstack/react-query"
import { Check, FileText, Pencil, Plus, Send, Trash2, Undo2 } from "lucide-react"
import { type ReactNode, useId, useState } from "react"
import { Link, useParams, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { BookBrief, BookChange, BookChanges, BookDecision, BookLine, BookVersion, PipelineChoices, Skillbook as Book } from "@/api/types"
import { Choice } from "@/components/more"
import { Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError, ReadState, type Tone } from "@/components/ui"
import { ConfirmWindow, Window } from "@/components/Window"
import { people, plural } from "@/lib/course"
import { day } from "@/lib/format"
import { inBrief, titleOf } from "@/lib/roles"
import { useAgain } from "@/shared/again"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { FaceOf } from "@/shared/Picker"
import { ReportEditor } from "@/shared/ReportEditor"
import { Asks, Sections, Words } from "@/shared/Standing"
import { useTrail } from "@/shared/trail"
import { bookPath, qualificationPath, ReasonWindow } from "./parts"

/** The Skillbook of a Work Role: what somebody shows on the job before they work alone. Everybody in the Organization reads
 * the one in use. Whoever decides in the role changes it: what they suggest gathers in the next version, and somebody who
 * changed none of it approves that. */
export function Skillbook() {
  const id = Number(useParams().id), asked = Number(useSearchParams()[0].get("version"))
  const book = useLive<Book>(["skillbook", id], `/api/work-roles/${id}/skillbook`), b = book.data
  useTrail(b && { name: titleOf(b), to: qualificationPath(b.id) }, "Skillbook")
  if (book.error instanceof ApiError && book.error.status === 404) return <><h1 className="mb-4.5">Skillbook</h1><EmptyState title="This Skillbook is not yours to see" action={<Button asChild variant="normal"><Link to="/org/qualifications">Qualifications</Link></Button>}>It belongs to an Organization you are not in, or there is no such qualification.</EmptyState></>
  return (
    <>
      {book.isPending && <><h1 className="mb-4.5">Skillbook</h1><Loading what="the Skillbook" /></>}
      {book.isError && <ReadError what="The Skillbook" error={book.error} onRetry={() => book.refetch()} retrying={book.isFetching} stale={!!b} className="mb-4" />}
      {b && <One key={b.id} b={b} asked={asked} />}
    </>
  )
}

/** What a change does to a line item, with its color. */
const CHANGE: Record<string, [Tone, string]> = { new: ["ok", "New"], asks: ["warn", "Asks for something else"], words: ["info", "Only the words"], moved: ["info", "Moved"], removed: ["bad", "Taken out"] }
const STATES: Record<string, [Tone, string]> = { draft: ["warn", "Being prepared"], review: ["warn", "Waits for approval"], published: ["ok", "In use"], replaced: ["dim", "Replaced"] }

type Doing = { line?: BookLine; section?: string } | "intro"

function One({ b, asked }: { b: Book; asked: number }) {
  const all: BookBrief[] = [...(b.preparing ? [b.preparing] : []), ...b.versions]
  const number = all.some((v) => v.number === asked) ? asked : (b.preparing ?? b.published)?.number ?? 0
  const live = [b.preparing, b.published].find((v) => v?.number === number)
  const old = useQuery({ queryKey: ["skillbook", b.id, "version", number], queryFn: () => api<BookVersion>(`/api/work-roles/${b.id}/skillbook/${number}`), enabled: number > 0 && !live })
  const v = live ?? old.data, preparing = v && v === b.preparing
  const edits = b.answers && !b.archived && (preparing || !b.preparing && (v === b.published || !v))
  const [doing, setDoing] = useState<Doing>()
  const sections = [...new Set(v?.lines.map((l) => l.section))], beside = preparing || b.answers && !live && !!v
  return (
    <div className={beside ? undefined : "max-w-5xl"}>
      <PageHeader title={<>Skillbook of {b.name}</>} line={<>{b.level && `${b.level}. `}{b.organization}. What somebody shows on the job before they work alone.</>}>
        {edits && v && <Button type="button" variant="add" onClick={() => setDoing({ section: sections.at(-1) ?? "" })}><Plus aria-hidden /> Add a line item</Button>}
      </PageHeader>
      {all.length > 1 && (
        <nav aria-label="Versions" className="mb-5 flex flex-wrap gap-1.5">
          {all.slice(0, 6).map((x) => <Link key={x.id} to={bookPath(b.id, x.number)} replace className="chip" aria-current={x.number === number ? "page" : undefined}>Version {x.number}<span className="n">{STATES[x.state]?.[1]}</span></Link>)}
        </nav>
      )}
      {!number && (b.answers && !b.archived
        ? <EmptyState title="No Skillbook yet" action={<Button type="button" onClick={() => setDoing({ section: "" })}><Plus aria-hidden /> Write the first line item</Button>}>Write down, one line item each, what somebody has to show a trainer on the job: a task they do, or a Simulation they take part in. Another trainer or an Owner approves it, and then trainers sign.</EmptyState>
        : <EmptyState title="No Skillbook yet">Its trainers write one.</EmptyState>)}
      {!live && number > 0 && <ReadState query={old} what={`version ${number}`} />}
      {v && (
        <div className={beside ? "grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(19rem,25rem)]" : undefined}>
          <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-5">
            {preparing && <p className="text-small text-muted xl:hidden"><a href="#approve" className="underline">What it changes, and who approves it</a></p>}
            {!live && v.changes ? <Note tone="info">This is version {v.number} as it was published{v.publishedAt && `, ${day(v.publishedAt)}`}{b.versions.some((x) => x.number < v.number) && ", with what it changed in the one before"}.</Note> : null}
            {(v.intro || edits) && (
              <section aria-labelledby="intro" className="panel">
                <h2 id="intro" className="section-title">What it is about{v.newIntro && <Badge tone="info">Changed</Badge>}</h2>
                {v.intro ? <Words text={v.intro} /> : <p className="text-small text-muted">Nothing is written yet. Say how trainers work with it, or leave it out.</p>}
                {edits && <Button type="button" variant={v.intro ? "edit" : "add"} size="sm" className="mt-3" onClick={() => setDoing("intro")}>{v.intro ? <><Pencil aria-hidden /> Change the text</> : <><FileText aria-hidden /> Add a text</>}</Button>}
              </section>
            )}
            <Sections items={v.lines} after={edits ? (section) => <Button type="button" variant="add" size="sm" onClick={() => setDoing({ section })}><Plus aria-hidden /> Add here<span className="sr-only">: {section || "without a section"}</span></Button> : undefined}
              row={(l, n) => <Line l={l} n={n} first={!b.versions.length} onEdit={edits ? () => setDoing({ line: l, section: l.section }) : undefined} undo={edits && l.change ? <Undo b={b} v={v} l={l} /> : undefined} />} />
          </div>
          {preparing && <Prepared b={b} v={v} />}
          {!live && b.answers && v.byEmail && <p className="panel text-small text-muted">Approved by <b className="text-ink">{nameOf(v.byEmail, v.byName)}</b>{v.publishedAt && `, ${day(v.publishedAt)}`}.</p>}
        </div>
      )}
      {doing === "intro" && v && <IntroWindow b={b} v={v} onClose={() => setDoing(undefined)} />}
      {doing && doing !== "intro" && <LineWindow b={b} v={v} {...doing} onClose={() => setDoing(undefined)} />}
    </div>
  )
}

/** One line item, and beside a version before, what was changed in it, by whom and why. */
function Line({ l, n, first, onEdit, undo }: { l: BookLine; n: number; first: boolean; onEdit?: () => void; undo?: ReactNode }) {
  const out = l.change === "removed", [tone, word] = CHANGE[l.change ?? ""] ?? []
  return (
    <>
      <span className="w-5 flex-none text-right text-muted" aria-hidden>{n}</span>
      <div className="grid min-w-[min(100%,14rem)] flex-1 gap-1.5">
        {tone && !first && <span><Badge tone={tone}>{word}</Badge></span>}
        {l.was && !out && <del className="block text-muted"><span className="sr-only">Before: </span><Words text={l.was} /></del>}
        {out ? <del className="text-muted"><Asks x={l} /></del> : <Asks x={l} />}
        {l.change && !first && (l.byEmail || l.reason) && <p className="text-small text-muted">{l.byEmail && nameOf(l.byEmail, l.byName)}{l.reason && `: “${l.reason}”`}</p>}
      </div>
      {(onEdit || undo) && <span className="acts">{undo}{onEdit && !out && <Button type="button" variant="edit" size="sm" onClick={onEdit}><Pencil aria-hidden /> Change<span className="sr-only"> line item {n}</span></Button>}</span>}
    </>
  )
}

/** Sends changes of the Skillbook, on what the page showed of it. */
function useChange(b: Book, v: BookVersion | undefined, onDone?: () => void) {
  const again = useAgain()
  return useMutation({
    mutationFn: (x: { intro?: string; change?: Partial<BookChange> }) => api(`/api/work-roles/${b.id}/skillbook/changes`, {
      versionId: v?.id ?? 0, revision: v?.revision ?? 0, intro: x.intro,
      changes: x.change ? [{ id: 0, revision: 0, section: "", text: "", scenarioId: 0, asks: false, removed: false, undo: false, reason: "", ...x.change }] : [],
    } satisfies BookChanges),
    onSuccess: onDone, onSettled: again,
  })
}

function Undo({ b, v, l }: { b: Book; v: BookVersion; l: BookLine }) {
  const m = useChange(b, v), fresh = l.change === "new"
  return (
    <>
      <Button type="button" variant={fresh ? "danger" : "normal"} size="sm" disabled={m.isPending} onClick={() => m.mutate({ change: { id: l.id, revision: l.revision, undo: true } })}>{fresh ? <><Trash2 aria-hidden /> Take out</> : <><Undo2 aria-hidden /> Undo</>}<span className="sr-only">: {inBrief(l.text) || l.scenario}</span></Button>
      {m.isError && <span role="alert" className="basis-full text-small text-danger">{m.error.message}</span>}
    </>
  )
}

/** Writes a line item or changes one: what it asks, where it stands, and, where one is in use, why and whether it asks for
 * something else. That decides whether a signature on it still counts. */
function LineWindow({ b, v, line: l, section = "", onClose }: { b: Book; v?: BookVersion; line?: BookLine; section?: string; onClose: () => void }) {
  const ids = useId(), used = !!b.published, had = used && !!l && l.change !== "new"
  const [kind, setKind] = useState<"text" | "run">(l?.scenarioId ? "run" : "text"), [text, setText] = useState(l?.text ?? ""), [run, setRun] = useState(l?.scenarioId ?? 0)
  const [under, setUnder] = useState(section), [before, setBefore] = useState<number>(), [reason, setReason] = useState(l?.change ? l.reason ?? "" : ""), [asks, setAsks] = useState(l?.change === "asks" ? true : undefined), [out, setOut] = useState(false)
  const choices = useQuery({ queryKey: ["work-role-choices", "pipeline"], queryFn: () => api<PipelineChoices>("/api/org/choices"), enabled: kind === "run" })
  const m = useChange(b, v, onClose), scenario = kind === "run" ? run : 0
  const runs = choices.data ? [...(l?.scenarioId && !choices.data.scenarios.some((s) => s.id === l.scenarioId) ? [{ id: l.scenarioId, name: l.scenario! }] : []), ...choices.data.scenarios] : []
  const sections = [...new Set(v?.lines.map((x) => x.section).filter(Boolean))], beside = (v?.lines ?? []).filter((x) => x.section === under.trim() && x.id !== l?.id && x.change !== "removed")
  const words = had && !out && text.trim() !== l.text, other = had && !out && scenario !== (l.scenarioId ?? 0) // another Simulation always asks for something else
  const mustSay = words && !other, ready = (out || (kind === "text" ? text.trim() !== "" : run > 0)) && (!used || reason.trim() !== "") && (!mustSay || asks !== undefined)
  const send = () => m.mutate({ change: { id: l?.id ?? 0, revision: l?.revision ?? 0, section: out ? l!.section : under, text: out ? l!.text : text, scenarioId: out ? l!.scenarioId ?? 0 : scenario, asks: mustSay ? asks : l?.change === "asks" || other, removed: out, reason, before: out ? undefined : before } })
  const next = b.preparing?.number ?? (b.published ? b.published.number + 1 : 1)
  return (
    <Window title={l ? "Change a line item" : "New line item"} line={used ? `It goes into version ${next}. Version ${b.published!.number} stays in use until that is approved.` : "One thing somebody shows, in words a trainer can judge by."} busy={m.isPending} onClose={onClose} className="max-w-2xl">
      <form className="mt-3 grid gap-4" onSubmit={(e) => { e.preventDefault(); if (ready) send() }}>
        {had && <label className="flex items-center gap-2.5"><input type="checkbox" className="size-4.5" checked={out} onChange={(e) => setOut(e.target.checked)} /> Take it out of the Skillbook</label>}
        {!out && <>
          <fieldset className="grid gap-2 sm:grid-cols-2"><legend className="mb-1.5 text-small font-semibold">What they do</legend>
            <Choice name={ids + "k"} title="Show a task" checked={kind === "text"} onPick={() => setKind("text")}>On the job, in front of a trainer.</Choice>
            <Choice name={ids + "k"} title="Take part in a Simulation" checked={kind === "run"} onPick={() => setKind("run")}>A trainer signs on the run itself.</Choice>
          </fieldset>
          {kind === "run" && <div><ReadState query={choices} what="Scenarios" />{choices.data && <><Label htmlFor={ids + "run"} className="mb-1.5 text-small font-semibold">Simulation</Label>
            <select id={ids + "run"} className="input" required value={run || ""} onChange={(e) => setRun(Number(e.target.value))}><option value="">{runs.length ? "Choose a Scenario" : "No Scenario can be planned now"}</option>{runs.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</select></>}</div>}
          <div><p className="mb-1.5 text-small font-semibold">{kind === "run" ? <>What to look at <span className="font-normal text-muted">(optional)</span></> : "What they show"}</p><ReportEditor value={text} onChange={setText} label={kind === "run" ? "What to look at" : "What they show"} /></div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div><Label htmlFor={ids + "s"} className="mb-1.5 text-small font-semibold">Section</Label><Input id={ids + "s"} list={ids + "l"} maxLength={80} autoComplete="off" placeholder="Seeing what is there" value={under} onChange={(e) => { setUnder(e.target.value); setBefore(undefined) }} /><datalist id={ids + "l"}>{sections.map((s) => <option key={s} value={s} />)}</datalist></div>
            {beside.length > 0 && <div><Label htmlFor={ids + "b"} className="mb-1.5 text-small font-semibold">Place</Label>
              <select id={ids + "b"} className="input" value={before ?? ""} onChange={(e) => setBefore(e.target.value === "" ? undefined : Number(e.target.value))}>
                <option value="">{l && under === l.section ? "Where it is" : "Last in the section"}</option>{l && under === l.section && <option value={0}>Last in the section</option>}
                {beside.map((x) => <option key={x.id} value={x.id}>Before: {(inBrief(x.text) || x.scenario || "").slice(0, 60)}</option>)}
              </select></div>}
          </div>
          {mustSay && <fieldset className="grid gap-2"><legend className="mb-1.5 text-small font-semibold">Beside version {b.published!.number}, what is different?</legend>
            <Choice name={ids + "a"} title="Only the words change" checked={asks === false} onPick={() => setAsks(false)}>It asks for the same. Every signature on it stays.</Choice>
            <Choice name={ids + "a"} title="It asks for something else" checked={asks === true} onPick={() => setAsks(true)}>Whoever has it signed shows it again. Who is certified stays certified.</Choice>
          </fieldset>}
          {other && <Note tone="info">Another Simulation asks for something else: whoever has it signed needs a new signature.</Note>}
        </>}
        {used && <div><Label htmlFor={ids + "r"} className="mb-1.5 text-small font-semibold">Why</Label><textarea id={ids + "r"} className="input" rows={2} required maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} /><p className="mt-1 text-small text-muted">Whoever approves the version reads it beside the change.</p></div>}
        {m.isError && <Note tone="bad" role="alert">{m.error.message}</Note>}
        <div className="flex justify-end gap-2"><Button type="button" variant="plain" disabled={m.isPending} onClick={onClose}>Cancel</Button><Button type="submit" disabled={!ready || m.isPending}>{used ? `Put it into version ${next}` : "Save"}</Button></div>
      </form>
    </Window>
  )
}

function IntroWindow({ b, v, onClose }: { b: Book; v: BookVersion; onClose: () => void }) {
  const [text, setText] = useState(v.intro), m = useChange(b, v, onClose)
  return (
    <Window big title="What the Skillbook is about" line="Everybody in the Organization reads it above the line items." busy={m.isPending} onClose={onClose}>
      <form className="mt-3 grid gap-3" onSubmit={(e) => { e.preventDefault(); m.mutate({ intro: text }) }}>
        <ReportEditor value={text} onChange={setText} label="What the Skillbook is about" />
        {m.isError && <Note tone="bad" role="alert">{m.error.message}</Note>}
        <div className="flex justify-end gap-2"><Button type="button" variant="plain" disabled={m.isPending} onClick={onClose}>Cancel</Button><Button type="submit" disabled={m.isPending || text === v.intro}>Save</Button></div>
      </form>
    </Window>
  )
}

/** What the version being prepared changes for people, who changed it, and how it goes on. */
function Prepared({ b, v }: { b: Book; v: BookVersion }) {
  const me = useMe(), again = useAgain(), i = v.impact
  const [asking, setAsking] = useState<"publish" | "return" | "drop">()
  const m = useMutation({ mutationFn: ({ decision, reason = "" }: { decision: "send" | "return" | "publish" | "drop"; reason?: string }) => api(`/api/work-roles/${b.id}/skillbook/${decision}`, { versionId: v.id, revision: v.revision, reason } satisfies BookDecision), onSuccess: () => setAsking(undefined), onSettled: again })
  const ask = (x: typeof asking) => { m.reset(); setAsking(x) }
  const mine = v.editors?.length === 1 && v.editors[0].email === me?.email, review = v.state === "review", [tone, word] = STATES[v.state] ?? ["dim", v.state]
  const count = (k: string) => v.lines.filter((l) => l.change === k).length, first = !b.versions.length
  const effect = !first && i && (
    <div className="grid gap-1.5 text-small">
      <p>{i.partway ? <><b className="text-ink">{people(i.partway)}</b> {i.partway === 1 ? "is" : "are"} partway and {i.signatures ? <>{i.partway === 1 ? "needs" : "need"} <b className="text-gold">{plural(i.signatures, "new signature")}</b>{i.partway > 1 && " in all"}. Every other one stays.</> : "every signature stays."}</> : "Nobody is partway, so no signature is lost."}</p>
      {i.submitted > 0 && <p>{people(i.submitted)} submitted already and {i.submitted === 1 ? "is" : "are"} certified on the version they submitted.</p>}
      {i.certified > 0 && <p>{people(i.certified)} {i.certified === 1 ? "is" : "are"} certified, and that stays.</p>}
    </div>
  )
  return (
    <aside id="approve" aria-label={`Version ${v.number}`} className="grid gap-4 xl:sticky xl:top-[calc(var(--top)+1rem)]">
      <section className="panel grid gap-3">
        <h2 className="section-title">Version {v.number}</h2>
        <p><Badge tone={tone}>{word}</Badge></p>
        {v.returned && !review && <Note tone="warn"><b>Sent back.</b> “{v.returned}”</Note>}
        <p className="text-small text-muted">{first ? `The first version, with ${plural(v.items, "line item")}.` : Object.keys(CHANGE).filter(count).map((k) => `${count(k)} ${CHANGE[k][1].toLowerCase()}`).concat(v.newIntro ? ["a new text"] : []).join(", ") || "Nothing is changed yet."}</p>
        {effect}
        {!!v.editors?.length && <div><h3 className="part mb-2">Changed by</h3><ul className="grid gap-2">{v.editors.map((p) => <li key={p.id}><FaceOf p={p} size={26} /></li>)}</ul></div>}
        {!b.archived && <div className="flex flex-wrap gap-2">
          {!review && <Button type="button" disabled={m.isPending || !v.changes || !v.items} onClick={() => m.mutate({ decision: "send" })}><Send aria-hidden /> Send for approval</Button>}
          {review && v.approve && <Button type="button" disabled={m.isPending} onClick={() => ask("publish")}><Check aria-hidden /> Approve and publish</Button>}
          {review && <Button type="button" variant="edit" disabled={m.isPending} onClick={() => ask("return")}>Send back</Button>}
          {(b.owner || mine) && <Button type="button" variant="danger" disabled={m.isPending} onClick={() => ask("drop")}><Trash2 aria-hidden /> Discard</Button>}
        </div>}
        <p className="text-small text-muted">{review && !v.approve ? v.why && `${v.why[0].toUpperCase()}${v.why.slice(1)}.` : "Another trainer of it or an Owner approves it: somebody who changed none of it."}</p>
        {m.isError && !asking && <Note tone="bad" role="alert">{m.error.message}</Note>}
      </section>
      {asking === "publish" && (
        <ConfirmWindow title={`Publish version ${v.number}?`} action="Publish" tone="primary" busy={m.isPending} onConfirm={() => m.mutate({ decision: "publish" })} onCancel={() => setAsking(undefined)}>
          <div className="grid gap-2"><p>{first ? "People can ask for it from now on, and trainers sign." : "It takes the place of the one in use, which everybody can still read."}</p>{effect}{m.isError && <p role="alert" className="text-danger">{m.error.message}</p>}</div>
        </ConfirmWindow>
      )}
      {asking === "return" && <ReasonWindow title={`Send version ${v.number} back?`} line="Whoever changed it reads your reason here and goes on with it." action="Send back" busy={m.isPending} error={m.error} onGo={(reason) => m.mutate({ decision: "return", reason })} onCancel={() => setAsking(undefined)} />}
      {asking === "drop" && (
        <ConfirmWindow title={`Discard version ${v.number}?`} action="Discard" safeFirst busy={m.isPending} onConfirm={() => m.mutate({ decision: "drop" })} onCancel={() => setAsking(undefined)}>
          {plural(v.changes ?? 0, "change")} {v.changes === 1 ? "is" : "are"} lost for good.{b.published && ` Version ${b.published.number} stays in use as it is.`}
          {m.isError && <span role="alert" className="mt-2 block text-danger">{m.error.message}</span>}
        </ConfirmWindow>
      )}
    </aside>
  )
}
