import { useMutation } from "@tanstack/react-query"
import { Award, Check, CircleCheck, Crosshair, Undo2 } from "lucide-react"
import { useState } from "react"
import { Link, useParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { BookItem, RoleWay, Signature, SignReply, SignRequest, WithdrawRequest } from "@/api/types"
import { Choice } from "@/components/more"
import { Avatar, Badge, Bar, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { ConfirmWindow, Window } from "@/components/Window"
import { plural } from "@/lib/course"
import { day, minute } from "@/lib/format"
import { titleOf } from "@/lib/roles"
import { useAgain } from "@/shared/again"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { Event } from "@/shared/RoleEvent"
import { Asks, nextOf, Sections, SignedBy, StageBadge, Steps, stepsOf, Training, Words } from "@/shared/Standing"
import { useTrail } from "@/shared/trail"
import { type Deciding, qualificationPath, ReasonWindow, useDecide } from "./parts"

/** One person on the way through a Work Role, for whoever decides in it: a trainer signs what they were shown, and an Owner
 * certifies. It is made to be used on a phone beside the person, too. */
export function OnTheWay() {
  const { id, person } = useParams()
  const way = useLive<RoleWay>(["work-role", String(id), "way", person], `/api/work-roles/${id}/people/${person}/way`), w = way.data
  useTrail(w && { name: titleOf(w), to: qualificationPath(w.id) }, w && nameOf(w.person.email, w.person.name))
  if (way.error instanceof ApiError && [403, 404].includes(way.error.status ?? 0)) return <><h1 className="mb-4.5">On the way</h1><EmptyState title="This is not yours to see" action={<Button asChild variant="normal"><Link to="/org/qualifications">Qualifications</Link></Button>}>Whoever trains a qualification and the Owners of its Organization see how far somebody is in it.</EmptyState></>
  return (
    <>
      {way.isPending && <><h1 className="mb-4.5">On the way</h1><Loading what="how far they are" /></>}
      {way.isError && <ReadError what="How far they are" error={way.error} onRetry={() => way.refetch()} retrying={way.isFetching} stale={!!w} className="mb-4" />}
      {w && <One key={`${w.id} ${w.person.id}`} w={w} />}
    </>
  )
}

/** What a tick stands for: a line item and what it asked when it was ticked. */
const key = (x: BookItem) => `${x.id} ${x.meaning}`

function One({ w }: { w: RoleWay }) {
  const me = useMe(), again = useAgain()
  const [ticked, setTicked] = useState<string[]>([]), [note, setNote] = useState("")
  const [run, setRun] = useState<BookItem>(), [off, setOff] = useState<Signature>()
  const s = w.standing, name = nameOf(w.person.email, w.person.name), own = me?.email === w.person.email, active = w.state === "active"
  const shown = active && s.skillbook !== "closed" && s.skillbook !== "requested"
  const sign = useMutation({
    mutationFn: (v: { items: BookItem[]; note: string; simulationId?: number }) => api<SignReply>(`/api/work-roles/${w.id}/people/${w.person.id}/signatures`, { versionId: w.versionId, items: v.items.map(({ id, meaning }) => ({ id, meaning })), note: v.note, simulationId: v.simulationId ?? 0 } satisfies SignRequest),
    onSuccess: () => { setTicked([]); setNote(""); setRun(undefined) }, onSettled: again,
  })
  const withdraw = useMutation({ mutationFn: (v: WithdrawRequest & { id: number }) => api(`/api/work-roles/${w.id}/people/${w.person.id}/signatures/${v.id}/withdraw`, { reason: v.reason } satisfies WithdrawRequest), onSuccess: () => setOff(undefined), onSettled: again })
  // What was signed or changed meanwhile is no longer chosen.
  const open = w.items.filter((x) => !x.signature && !x.scenarioId), chosen = open.filter((x) => ticked.includes(key(x)))
  const train = (w.pipeline.steps.length > 0 || w.pipeline.hidden) && (
    <section aria-labelledby="training">
      <h2 id="training" className="section-title mb-3">Training{s.steps > 0 && <span className="count">{s.done} of {s.steps}</span>}</h2>
      <Training p={w.pipeline} person over={s.stage === "certified"} />
    </section>
  )
  return (
    <>
      <PageHeader title={<span className="flex items-center gap-3"><Avatar email={w.person.email} avatar={w.person.avatar} size={44} /><span className="min-w-0 [overflow-wrap:anywhere]">{name}</span></span>} line={<><Link to={qualificationPath(w.id)} className="font-semibold text-ink hover:text-accent">{titleOf(w)}</Link>, {w.organization}</>}>
        <span className="flex flex-wrap gap-1.5">{active ? <StageBadge s={s} returned={!!w.returned} /> : <Badge tone="dim">{w.state === "requested" ? "Asks for it" : "Not in it now"}</Badge>}</span>
      </PageHeader>
      <Answer w={w} name={name} own={own} />
      {active && <div className="mb-6"><Steps steps={stepsOf(w.pipeline, w.items.length, s)} label={`How far ${name} is`} /></div>}
      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(20rem,28rem)]">
        <section aria-labelledby="book" className="min-w-0">
          <h2 id="book" className="section-title mb-3">Skillbook{s.version > 0 && <span className="count">Version {s.version}</span>}</h2>
          {!s.version ? <p className="panel none">It has no Skillbook in use yet.</p> : (
            <div className="grid gap-4">
              {shown && <div className="grid gap-1.5"><Bar label="Signed" value={s.signed} max={s.items} /><p className="text-small text-muted">{s.signed} of {s.items} signed.{w.signs && open.length > 0 && " Tick what they showed you, then sign once for all of it."}</p></div>}
              {!shown && <p className="panel none">{s.skillbook === "requested" ? "It is closed until somebody approves." : active ? `It opens once ${own ? "you ask" : "they ask"} and somebody approves.` : "It belongs to those who have the qualification."}</p>}
              {s.stage === "signing" && s.signed < s.items && !w.signs && !own && <Note tone="info">Only its trainers sign. An Owner marks who is one, on <Link className="underline" to={qualificationPath(w.id)}>{titleOf(w)}</Link>.</Note>}
              {w.intro && <details className="panel"><summary>About this Skillbook</summary><div className="mt-2"><Words text={w.intro} /></div></details>}
              <Sections items={w.items} row={(x, n) => <ItemRow x={x} n={n} shown={shown} signs={w.signs} ticked={ticked.includes(key(x))} tick={(on) => { sign.reset(); setTicked(on ? [...ticked, key(x)] : ticked.filter((k) => k !== key(x))) }} onRun={() => { sign.reset(); setRun(x) }} onOff={(g) => { withdraw.reset(); setOff(g) }} />} />
            </div>
          )}
          {w.signs && chosen.length > 0 && (
            <form aria-label="Sign" className="panel sticky bottom-[calc(var(--bottom)+0.5rem)] z-10 mt-4 border-accent! p-3! [background:var(--fill),var(--bg)]" onSubmit={(e) => { e.preventDefault(); sign.mutate({ items: chosen, note }) }}>
              <div className="flex flex-wrap items-center gap-2.5">
                <b role="status">{chosen.length} chosen</b>
                <Input aria-label="A note, if it needs one" placeholder="A note, if it needs one" maxLength={500} autoComplete="off" className="min-w-0 flex-[1_1_12rem]" value={note} onChange={(e) => setNote(e.target.value)} />
                <Button type="submit" disabled={sign.isPending}><Check aria-hidden /> Sign {chosen.length === 1 ? "it" : `all ${chosen.length}`}</Button>
              </div>
            </form>
          )}
          {sign.isError && !run && <Note tone="bad" role="alert" className="mt-3">{sign.error.message}</Note>}
          {sign.isSuccess && <p role="status" className="mt-3 text-small text-muted">{sign.data.signed ? `${plural(sign.data.signed, "line item")} signed.` : "Somebody else had signed that already."}</p>}
        </section>
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-6">
          {train}
          <section className="panel" aria-labelledby="history">
            <h2 id="history" className="section-title">What was decided</h2>
            <ol className="chk">{w.history.map((e, i) => <li key={i}><Event e={e} alone /></li>)}</ol>
          </section>
        </div>
      </div>
      {run && <RunWindow x={run} name={name} busy={sign.isPending} error={sign.error} onGo={(simulationId, note) => sign.mutate({ items: [run], note, simulationId })} onClose={() => setRun(undefined)} />}
      {off && <ReasonWindow title="Withdraw this signature?" line={`The line item is open again, and ${name} reads your reason. The signature stays in the record as withdrawn.`} action="Withdraw" busy={withdraw.isPending} error={withdraw.error} onGo={(reason) => withdraw.mutate({ id: off.id, reason })} onCancel={() => setOff(undefined)} />}
    </>
  )
}

/** One line item: to tick when they showed it, or who signed it. */
function ItemRow({ x, n, shown, signs, ticked, tick, onRun, onOff }: { x: BookItem; n: number; shown: boolean; signs: boolean; ticked: boolean; tick: (on: boolean) => void; onRun: () => void; onOff: (s: Signature) => void }) {
  const tickable = signs && !x.signature && !x.scenarioId, run = (id: number) => `/teach/simulations?id=${id}`
  const body = (
    <>
      {tickable ? <input type="checkbox" className="mt-0.5 size-6 flex-none" checked={ticked} onChange={(e) => tick(e.target.checked)} aria-label={`They showed ${n}`} />
        : x.signature ? <Check className="mt-0.5 size-5 flex-none text-green" aria-label="Signed" /> : <span className="w-5 flex-none text-right text-muted" aria-hidden>{n}</span>}
      <div className="grid min-w-0 flex-1 gap-1.5">
        <Asks x={x} />
        {x.signature && <SignedBy s={x.signature} run={run} />}
        {x.before?.map((b) => <span key={b.id}><SignedBy s={b} run={run} />{!b.withdrawnAt && <span className="text-small text-gold">It asked for something else then.</span>}</span>)}
      </div>
    </>
  )
  return (
    <>
      {tickable ? <label className="-m-2 flex min-w-0 flex-1 cursor-pointer items-start gap-3 rounded-md p-2 has-checked:bg-active">{body}</label> : <div className="flex min-w-0 flex-1 items-start gap-3">{body}</div>}
      {signs && x.signature && <Button type="button" variant="danger" size="sm" onClick={() => onOff(x.signature!)}><Undo2 aria-hidden /> Withdraw<span className="sr-only"> the signature of {n}</span></Button>}
      {signs && shown && !x.signature && !!x.scenarioId && <Button type="button" variant="normal" size="sm" onClick={onRun}><Crosshair aria-hidden /> Sign on a run<span className="sr-only">: {x.scenario}</span></Button>}
    </>
  )
}

/** Signs a Simulation on one run of it, in which the person had a Range. */
function RunWindow({ x, name, busy, error, onGo, onClose }: { x: BookItem; name: string; busy: boolean; error: Error | null; onGo: (run: number, note: string) => void; onClose: () => void }) {
  const runs = (x.runs ?? []).filter((r) => r.took && (r.state === "live" || r.state === "ended"))
  const [at, setAt] = useState((runs.find((r) => r.approvedAt) ?? runs[0])?.id ?? 0), [note, setNote] = useState("")
  if (!runs.length) return (
    <ConfirmWindow title={x.scenario ?? "Simulation"} onCancel={onClose}>{name} did not take part in a run of it yet. Plan one in Teach, and sign here once they did it.</ConfirmWindow>
  )
  return (
    <Window title={`Sign ${x.scenario}?`} line={`Choose the run in which ${name} showed it. The signature leads to it.`} busy={busy} onClose={onClose}>
      <form className="mt-3 grid gap-3" onSubmit={(e) => { e.preventDefault(); onGo(at, note) }}>
        <fieldset className="grid gap-2"><legend className="sr-only">Run</legend>
          {runs.map((r) => <Choice key={r.id} name="run" title={r.name} checked={at === r.id} onPick={() => setAt(r.id)}>{minute(r.startsAt)}. {r.state === "live" ? "Goes on now." : r.approvedAt ? `Approved ${day(r.approvedAt)}.` : "Not approved by whoever ran it."}</Choice>)}
        </fieldset>
        <div><Label htmlFor="run-note" className="mb-1.5 text-small font-semibold">Note <span className="font-normal text-muted">(optional)</span></Label><Input id="run-note" maxLength={500} autoComplete="off" value={note} onChange={(e) => setNote(e.target.value)} /></div>
        {error && <p role="alert" className="text-small text-danger">{error.message}</p>}
        <div className="flex justify-end gap-2"><Button type="button" variant="plain" disabled={busy} onClick={onClose}>Cancel</Button><Button type="submit" disabled={busy || !at}>Sign</Button></div>
      </form>
    </Window>
  )
}

const ASKS: Partial<Record<Deciding, [title: (n: string) => string, line: string, action: string]>> = {
  decline: [(n) => `Decline ${n}?`, "They stay out of it, read your reason and can ask again.", "Decline"],
  "decline-skillbook": [(n) => `Decline the Skillbook for ${n}?`, "It stays closed. They read your reason and can ask again.", "Decline"],
  qualify: [(n) => `Record ${n} as Qualified?`, "For what they did elsewhere, before or without this training. The day and your reason stay in the record.", "Record as Qualified"],
  return: [(n) => `Send it back to ${n}?`, "Their Skillbook opens again with every signature in place. They and their trainers read what is missing.", "Send back"],
}

/** What waits for an answer about this person, on top: a request, their Skillbook, or whether they are certified. */
function Answer({ w, name, own }: { w: RoleWay; name: string; own: boolean }) {
  const decide = useDecide(), [asking, setAsking] = useState<Deciding>()
  const s = w.standing, left = w.pipeline.steps.filter((x) => x.status !== "passed").length, unsigned = s.items - s.signed
  const go = (decision: Deciding, reason = "") => decide.mutate({ role: w.id, person: w.person.id, decision, reason, revision: w.revision }, { onSuccess: () => setAsking(undefined) })
  const ask = (d: Deciding) => { decide.reset(); setAsking(d) }
  const words = asking && ASKS[asking], last = w.history[0]
  const wait = w.state === "requested" ? "role" : s.skillbook === "requested" ? "book" : s.skillbook === "submitted" ? "certify" : undefined
  return (
    <div className="mb-5 grid gap-3 empty:hidden">
      {s.certifiedAt && <Note tone="ok"><b>Certified</b> since {day(s.certifiedAt)}, on version {s.version}. That is for good.</Note>}
      {w.returned && <Note tone="warn"><b>Sent back{w.returned.byEmail && ` by ${nameOf(w.returned.byEmail, w.returned.byName)}`}, {day(w.returned.at)}.</b> “{w.returned.reason}”</Note>}
      {own && <Note tone="info">This is your own. Somebody else signs and decides. Yours is in Learn, under <Link className="underline" to={`/qualifications/${w.id}`}>Qualifications</Link>.</Note>}
      {!own && wait && (
        <section className="panel waits flex flex-wrap items-center gap-x-5 gap-y-3" aria-label="Waits for an answer">
          <div className="min-w-[min(100%,16rem)] flex-1 [overflow-wrap:anywhere]">
            <h2 className="name">{wait === "role" ? `${name} asks for it` : wait === "book" ? `${name} asks for the Skillbook` : w.certifies ? `Certify ${name}?` : "With an Owner"}</h2>
            {last?.reason && wait !== "certify" && <p className="text-muted">“{last.reason}”</p>}
            {wait === "book" && <p className="text-small text-muted">{left ? `Still to do of the training: ${plural(left, "step")}. You can open it all the same.` : "The training is done."}</p>}
            {wait === "certify" && <p className="text-small text-muted">{w.certifies ? "Certified means that they work alone, and it is for good." : "Only an Owner of the Organization certifies. An Admin who has to is named an Owner first."}</p>}
            {wait === "certify" && unsigned > 0 && <p className="text-small text-gold">{plural(unsigned, "line item")} lost the signature since they submitted. Send it back, or have a trainer sign again.</p>}
            {wait === "certify" && left > 0 && !s.qualifiedAt && <p className="text-small text-gold">Still to do of the training: {plural(left, "step")}. You decide whether that matters.</p>}
            {wait === "certify" && w.buildsOn && <p className={`mt-1 text-small ${w.buildsOn.has ? "text-muted" : "text-gold"}`}>It usually stands on {w.buildsOn.name}, which they {w.buildsOn.has ? "have" : "do not have. You decide whether that matters"}.</p>}
          </div>
          <span className="acts">
            {wait === "role" && <><Button type="button" variant="add" disabled={decide.isPending} onClick={() => go("approve")}><Check aria-hidden /> Approve</Button><Button type="button" variant="danger" onClick={() => ask("decline")}>Decline</Button></>}
            {wait === "book" && <><Button type="button" disabled={decide.isPending} onClick={() => go("open-skillbook")}>Open their Skillbook</Button><Button type="button" variant="danger" onClick={() => ask("decline-skillbook")}>Decline</Button></>}
            {wait === "certify" && w.certifies && <><Button type="button" disabled={unsigned > 0} onClick={() => ask("certify")}><Award aria-hidden /> Certify</Button><Button type="button" variant="edit" onClick={() => ask("return")}>Send back</Button></>}
          </span>
        </section>
      )}
      {!own && w.answers && w.state === "active" && !s.qualifiedAt && s.stage !== "certified" && !w.archived && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2"><p className="min-w-0 flex-1 text-small text-muted">{nextOf(w) || "Not Qualified yet."}</p><Button type="button" variant="add" size="sm" className="ml-auto" onClick={() => ask("qualify")}><CircleCheck aria-hidden /> Record as Qualified</Button></div>
      )}
      {decide.isError && !asking && <Note tone="bad" role="alert">{decide.error.message}</Note>}
      {words && <ReasonWindow title={words[0](name)} line={words[1]} action={words[2]} busy={decide.isPending} error={decide.error} onGo={(reason) => go(asking, reason)} onCancel={() => setAsking(undefined)} />}
      {asking === "certify" && (
        <ConfirmWindow title={`Certify ${name}?`} action="Certify" tone="primary" busy={decide.isPending} onConfirm={() => go("certify")} onCancel={() => setAsking(undefined)}>
          They are certified as {titleOf(w)} from today, on version {s.version} of its Skillbook. Nobody takes that back, and a new version does not open it again.
          {decide.isError && <span role="alert" className="mt-2 block text-danger">{decide.error.message}</span>}
        </ConfirmWindow>
      )}
    </div>
  )
}
