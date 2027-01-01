import { BookOpen, Check, Circle, Send } from "lucide-react"
import { useState } from "react"
import { Link, useParams } from "react-router"
import { ApiError } from "@/api/client"
import type { RoleWay } from "@/api/types"
import { Bar, Button, EmptyState, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { plural } from "@/lib/course"
import { day } from "@/lib/format"
import { titleOf } from "@/lib/roles"
import { useLive } from "@/shared/live"
import { FaceOf } from "@/shared/Picker"
import { Event } from "@/shared/RoleEvent"
import { Asks, nextOf, Sections, SignedBy, StageBadge, Steps, stepsOf, Training, Words } from "@/shared/Standing"
import { useTrail } from "@/shared/trail"
import { AskWindow, useStep } from "@/shared/asking"

/** One Work Role or certification of the person, or one they can ask for: what it asks of them, how far they are, who signed
 * what, and the one thing to do next. */
export function Qualification() {
  const id = Number(useParams().id)
  const way = useLive<RoleWay>(["learn-roles", id], `/api/learn/roles/${id}`), w = way.data
  useTrail(w && titleOf(w))
  if (way.error instanceof ApiError && way.error.status === 404) return <><h1 className="mb-4.5">Qualification</h1><EmptyState title="This qualification is not yours to see" action={<Button asChild variant="normal"><Link to="/qualifications">Your qualifications</Link></Button>}>It belongs to an Organization you are not in, or there is no such qualification.</EmptyState></>
  return (
    <>
      {way.isPending && <><h1 className="mb-4.5">Qualification</h1><Loading what="the qualification" /></>}
      {way.isError && <ReadError what="The qualification" error={way.error} onRetry={() => way.refetch()} retrying={way.isFetching} stale={!!w} className="mb-4" />}
      {w && <One w={w} />}
    </>
  )
}

function One({ w }: { w: RoleWay }) {
  const [doing, setDoing] = useState<"ask" | "ask-skillbook" | "submit">()
  const back = useStep(w, "withdraw"), backBook = useStep(w, "withdraw-skillbook"), submit = useStep(w, "submit", () => setDoing(undefined))
  const s = w.standing, active = w.state === "active", name = titleOf(w), cert = w.kind === "certification"
  const left = w.pipeline.steps.filter((x) => x.status !== "passed"), steps = stepsOf(w.pipeline, w.items.length, active ? s : undefined)
  const shown = active && s.skillbook !== "closed" && s.skillbook !== "requested"
  const first = w.askBook && s.stage !== "training" // the next step, or one that can wait
  const sent = w.history.find((e) => e.kind === "submitted")
  return (
    <>
      <PageHeader title={w.name} line={<>{w.description && <span className="block">{w.description}</span>}<span className="block text-small">{cert ? "Certification" : "Work Role"} of {w.organization}{w.level && `, level ${w.level}`}</span></>}>
        {active && <span className="flex flex-wrap gap-1.5"><StageBadge s={s} returned={!!w.returned} /></span>}
        {w.submit && <Button type="button" onClick={() => { submit.reset(); setDoing("submit") }}><Send aria-hidden /> Submit for certification</Button>}
        {w.open && <Button type="button" onClick={() => setDoing("ask")}>Ask for it</Button>}
        {first && <Button type="button" onClick={() => setDoing("ask-skillbook")}><BookOpen aria-hidden /> Ask for the Skillbook</Button>}
      </PageHeader>
      <div className="mb-5 grid gap-3 empty:hidden">
        {w.state === "requested" && <Waiting text="You asked for it. An Owner or a trainer of it answers." busy={back.isPending} error={back.error} onBack={() => back.mutate({})} />}
        {s.skillbook === "requested" && <Waiting text="You asked for the Skillbook. An Owner or a trainer of it answers." busy={backBook.isPending} error={backBook.error} onBack={() => backBook.mutate({})} />}
        {w.returned && <Note tone="warn"><b>Sent back{w.returned.byEmail && ` by ${nameOf(w.returned.byEmail, w.returned.byName)}`}, {day(w.returned.at)}.</b> “{w.returned.reason}” Once it is in order, submit again.</Note>}
        {s.skillbook === "submitted" && <Note tone="info"><b>An Owner of {w.organization} has it</b>{sent && ` since ${day(sent.at)}`}, and certifies you or says what is missing.{s.signed < s.items && " A signature was withdrawn meanwhile: ask a trainer."}</Note>}
        {s.certifiedAt && <Note tone="ok"><b>You are certified</b> since {day(s.certifiedAt)}, on version {s.version} of the Skillbook. It stays, whatever changes later.</Note>}
        {active && nextOf(w) && !w.returned && !w.submit && <Note tone="info"><span className="line-clamp-2">{nextOf(w)}</span></Note>}
      </div>
      {steps.length > 1 && <section aria-labelledby="way" className="mb-6"><h2 id="way" className="section-title mb-3">{active ? "Your way" : "The way through it"}</h2><Steps steps={steps} label="The way through it" /></section>}
      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,24rem)]">
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-6">
          {(w.pipeline.steps.length > 0 || w.pipeline.hidden) && !shown && <Train w={w} active={active} />}
          <section aria-labelledby="book">
            <h2 id="book" className="section-title mb-3">Skillbook{s.version > 0 && <span className="count">Version {s.version}</span>}</h2>
            {!s.version ? <p className="panel none">It has no Skillbook yet. Its trainers write one: what you show on the job before you work alone.</p> : (
              <div className="grid gap-4">
                {shown ? <div className="grid gap-1.5"><Bar label="Signed" value={s.signed} max={s.items} /><p className="text-small text-muted">{s.signed} of {s.items} signed.{s.signed < s.items && " Show each to a trainer, who signs it here."}</p></div>
                  : <div className="panel none"><p>{active ? "This is what you will show. Trainers sign once your Skillbook is open." : "This is what somebody with it can show."}</p>{w.askBook && !first && <Button type="button" variant="normal" size="sm" className="ml-auto" onClick={() => setDoing("ask-skillbook")}>Ask for it early</Button>}</div>}
                {w.intro && <div className="panel"><Words text={w.intro} /></div>}
                <Sections items={w.items} row={(x, n) => (
                  <>
                    <span className="w-5 flex-none text-right text-muted" aria-hidden>{n}</span>
                    <div className="grid min-w-[min(100%,14rem)] flex-1 gap-1.5"><Asks x={x} />{x.before?.map((b) => <SignedBy key={b.id} s={b} run={(r) => `/simulations/${r}`} />)}</div>
                    {shown && (x.signature ? <span className="flex flex-[0_1_17rem] items-start gap-2"><Check className="mt-0.5 size-4 flex-none text-green" aria-label="Signed" /><SignedBy s={x.signature} run={(r) => `/simulations/${r}`} /></span>
                      : <span className="flex flex-[0_1_17rem] items-center gap-2 text-small text-muted"><Circle className="size-4 flex-none" aria-hidden />{x.before?.some((b) => !b.withdrawnAt) ? "It asks for something else now: show it again" : "Not signed"}</span>)}
                  </>
                )} />
              </div>
            )}
          </section>
          {(w.pipeline.steps.length > 0 || w.pipeline.hidden) && shown && <Train w={w} active={active} />}
        </div>
        <div className="grid min-w-0 gap-4 md:grid-cols-2 xl:grid-cols-1">
          <section className="panel" aria-labelledby="signers">
            <h2 id="signers" className="section-title">Its trainers</h2>
            {w.trainers.length ? <ul className="grid gap-2.5">{w.trainers.map((p) => <li key={p.id}><FaceOf p={p} /></li>)}</ul> : <p className="text-small text-muted">It has none now. An Owner of {w.organization} marks one.</p>}
          </section>
          {w.history.length > 0 && <section className="panel" aria-labelledby="history">
            <h2 id="history" className="section-title">What was decided</h2>
            <ol className="chk">{w.history.map((e, i) => <li key={i}><Event e={e} /></li>)}</ol>
          </section>}
        </div>
      </div>
      {(doing === "ask" || doing === "ask-skillbook") && <AskWindow x={w} step={doing} left={doing === "ask-skillbook" && left.length ? `${plural(left.length, "step")} of the training` : undefined} onClose={() => setDoing(undefined)} />}
      {doing === "submit" && (
        <ConfirmWindow title={`Submit ${name}?`} action="Submit" tone="primary" busy={submit.isPending} onConfirm={() => submit.mutate({ versionId: w.versionId })} onCancel={() => setDoing(undefined)}>
          All {s.items} line items are signed on version {s.version}. An Owner of {w.organization} looks at them and certifies you, or says what is missing.
          {submit.isError && <p role="alert" className="mt-2 text-danger">{submit.error.message}</p>}
        </ConfirmWindow>
      )}
    </>
  )
}

const Train = ({ w, active }: { w: RoleWay; active: boolean }) => (
  <section aria-labelledby="training">
    <h2 id="training" className="section-title mb-3">Training{w.standing.steps > 0 && active && <span className="count">{w.standing.done} of {w.standing.steps}</span>}</h2>
    <Training p={w.pipeline} person={active} you over={w.standing.stage === "certified"} />
  </section>
)

function Waiting({ text, busy, error, onBack }: { text: string; busy: boolean; error: Error | null; onBack: () => void }) {
  return (
    <Note tone="info">
      <span className="flex flex-wrap items-center gap-x-4 gap-y-2"><span className="min-w-0 flex-1">{text}</span><Button type="button" variant="normal" size="sm" disabled={busy} onClick={onBack}>Take it back</Button></span>
      {error && <p role="alert" className="mt-1 text-danger">{error.message}</p>}
    </Note>
  )
}
