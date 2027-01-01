import { Check, Play, RotateCcw, Send, Settings, ShieldCheck, Undo2, UserPlus } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Me, Project, ProjectDetail, ProjectRevision, Range, Release, ReleaseApprove, TestRun } from "@/api/types"
import { Button, Label, nameOf, Note, RankGem } from "@/components/ui"
import { ConfirmWindow, FormWindow, Window } from "@/components/Window"
import { RANKS } from "@/lib/blueprintFilter"
import { plural } from "@/lib/course"
import { isOpen, statesOf } from "@/lib/forge"
import { anyOf, leftOf, needsNobody, nextOf, type Step } from "@/lib/next"
import { minute } from "@/lib/format"
import { mayEnter } from "@/lib/sites"
import { useMe } from "@/shared/me"
import { SwitchTo } from "@/shared/ViewAs"
import { type Remarks, toSend } from "./Comments"
import { useForgeAct } from "./act"
import { CodeList, Replaces, Stops } from "./Code"
import { Standing } from "./Standing"
import type { Work } from "./edit/work"

/** What learners have of it now. */
function seenAs(d: ProjectDetail, learner: boolean) {
  const p = d.project
  if (learner && p.live) {
    const where = d.livePublic ? "public. Anyone signed in can find it." : "private. Learners need an assignment."
    const live = d.releases.find(r => r.number === p.live)
    return `Release ${p.live} is ${where}` + (live?.revision !== p.revision ? " This revision is a draft." : "")
  }
  if (p.live) return `${p.kind === "course" ? "Learners take" : "Range Units launch"} release ${p.live}.${statesOf(p).length > 1 ? " Your newer changes are not in it yet." : ""}`
  return p.state === "retired" ? "Nobody new gets it, and who began goes on." : "Learners cannot see this yet."
}

export const step = (r: Release, name: string) => `/api/forge/releases/${r.id}/review/${name}`

// What a publisher's own activity may give away, where Guildhall cannot see it.
const PUBLISHER_FEEDBACK = "It holds a publisher's cmi5 package, whose activities can show their own feedback, answers included, and Guildhall cannot see or stop that. In an Exam or a CTF, make sure nothing in them reveals what a Range Unit, a quiz or an Exam answer expects."

/** What to know before an approval. */
export const Before = ({ d, r }: { d: ProjectDetail; r: Release }) => (
  <>
    {r.code.length > 0 && <div className="mt-3"><p className="mb-1.5 text-small">It puts new code onto the Ludus server:</p><CodeList code={r.code} /></div>}
    <Stops of={r.stops} />
    {r.warnings.length > 0 && (
      <Note tone="warn" className="mt-3">
        <b>Before you publish</b>
        <ul aria-label="Warnings" className="mt-1 list-disc pl-4 [overflow-wrap:anywhere]">{r.warnings.map((w) => <li key={w}>{w}</li>)}</ul>
      </Note>
    )}
    {d.files.some((f) => f.path.endsWith("/cmi5.zip")) && <Note tone="warn" className="mt-3">{PUBLISHER_FEEDBACK}</Note>}
  </>
)

/** The approval of exactly the digest shown, which makes it live. ready: what it rests on was read. */
export function Approve({ d, r, ready = true, action, onDone, children }: { d: ProjectDetail; r: Release; ready?: boolean; action: [string, string]; onDone: () => void; children?: ReactNode }) {
  const [rank, setRank] = useState(r.rank)
  const [reason, setReason] = useState("")
  // Asked once, when people first get it, and of an Admin. An Exam is only ever assigned.
  const first = r.kind === "course" && !d.project.live && !d.exam
  const asks = first && !!useMe()?.isAdmin
  const [open, setOpen] = useState(true)
  const approve = useForgeAct(() => api<Release>(step(r, "approve"), { digest: r.digest, rank, reason: reason.trim(), ...(asks ? { public: open } : {}) } satisfies ReleaseApprove), onDone)
  return (
    <form onSubmit={(e) => { e.preventDefault(); approve.mutate(undefined) }}>
      {asks && (
        <fieldset className="mt-3.5">
          <legend className="text-small font-semibold">Who can take it</legend>
          {([["Everyone who signs in", true], ["Only people it is assigned to", false]] as const).map(([label, value]) => (
            <label key={label} className="mt-2 flex items-center gap-2.5"><input type="radio" name="public" className="size-4" checked={open === value} onChange={() => setOpen(value)} /> {label}</label>
          ))}
        </fieldset>
      )}
      {first && !asks && <p className="mt-3 text-small text-muted">Only people it is assigned to can take it, until an Admin opens it to everyone.</p>}
      {r.kind === "course" && d.project.live > 0 && <p className="mt-3 text-small text-muted">Who began the release before stays on it: an Instructor moves them on the Assignment.</p>}
      {r.kind === "design" && (
        <div className="mt-3.5">
          <Label htmlFor="rank" className="mb-1.5 text-small font-semibold">Rank: how hard it is</Label>
          <span className="flex items-center gap-2">
            <select id="rank" required value={rank} onChange={(e) => setRank(e.target.value)} className="input w-auto">
              <option value="">Choose</option>
              {RANKS.map((x) => <option key={x}>{x}</option>)}
            </select>
            <RankGem rank={rank} small decorative />
          </span>
        </div>
      )}
      {r.untested && (
        <div className="mt-3.5">
          <Label htmlFor="reason" className="mb-1.5 text-small font-semibold">Why publish it without a passed test run</Label>
          <textarea id="reason" required rows={2} maxLength={4000} value={reason} onChange={(e) => setReason(e.target.value)} className="input" />
        </div>
      )}
      {approve.isError && <Note tone="bad" role="alert" className="mt-3">{approve.error.message}</Note>}
      <div className="mt-5 flex flex-wrap justify-end gap-2.5">
        {children}
        <Button type="submit" disabled={!ready || approve.isPending || (!!r.untested && !reason.trim())}><Send aria-hidden /> {approve.isPending ? action[1] : action[0]}</Button>
      </div>
    </form>
  )
}

/** Has a solution done on a test Range graded. */
export const useGrade = () => useForgeAct(({ t, answers }: { t: TestRun; answers: Record<string, string> }) => api(`/api/forge/tests/${t.id}/solved`, { answers }))
/** How the server's grading says that a Check takes a typed answer and got none (reasonNoAnswer in internal/ranges). */
export const NO_ANSWER = "No answer was given."
export const typedOf = (t: TestRun) => t.untouched.filter((c) => c.reason === NO_ANSWER)
export const answerId = (t: TestRun, key: string) => `answer-${t.id}-${key}`

/** Where the project stands, what comes next, and the one button that does it. view: the part of the page being looked at.
 * show opens another; fix goes to the first problem. */
export function Way({ d, me, at, w, remarks, view, show, fix }: { d: ProjectDetail; me: Me; at: string; w: Work; remarks: Remarks; view: string; show: (tab?: string) => void; fix: () => void }) {
  const p = d.project
  const { step: now, unit, who } = nextOf(d, me, w.dirty)
  const open = d.releases.find(isOpen)
  const r = open?.revision === p.revision ? open : undefined
  const [asking, setAsking] = useState<{ what: "publish" | "let"; r: Release } | "send" | "back" | null>(null)
  const close = () => setAsking(null)

  // A release holds exactly the newest revision, so what is tested, reviewed and published is one and the same.
  const release = async () => r ?? api<Release>(`${at}/release`, { base: p.revision, revision: 0 } satisfies ProjectRevision)
  const start = (r: Release) => api<Range>(`/api/forge/releases/${r.id}/test`, { unit: unit ?? leftOf(r)[0] ?? "", workstation: "" })
  const test = useForgeAct(async () => {
    const r = await release()
    if (r.code.length === 0 || r.codeBy) return start(r).then(() => undefined)
    return r.whyNot ? undefined : r // an Admin lets its code in first: this one may, or the page names who
  }, (r) => { if (r) setAsking({ what: "let", r }); else show("test-runs") })
  const own = !open || open.submittedBy === me.email
  const letIn = useForgeAct(async (r: Release) => {
    await api<Release>(step(r, "code"), { digest: r.digest, rank: "", reason: "" })
    if (own) await start(r)
  }, () => { close(); show("test-runs") })
  const publish = useForgeAct(release, (r) => setAsking({ what: "publish", r }))
  const send = useForgeAct(async ({ note, reviewer }: { note: string; reviewer: string }) => {
    const target = await release()
    return api<Release>(step(target, "submit"), { note, reviewer })
  }, () => { close(); show("review") })
  const live = useForgeAct((r: Release) => api<Release>(step(r, "publish"), {}), () => show())
  const grade = useGrade()
  const solving = r?.tests.find((t) => t.unit === unit && t.mine && t.state === "solve")
  const solved = () => {
    const first = solving && typedOf(solving)[0]
    if (!first) return grade.mutate({ t: solving!, answers: {} })
    show("test-runs")
    setTimeout(() => document.getElementById(answerId(solving, first.key))?.focus())
  }
  const busy = test.isPending || publish.isPending || letIn.isPending || send.isPending
  const failed = [test, publish, live, grade].find((m) => m.isError)?.error
  const name = unit && d.testUnits > 1 ? unit : "it"
  const size = d.testRamGB ? ` It takes ${d.testRamGB} GB of RAM.` : ""
  const again = r?.tests.some((t) => t.unit === unit && t.state === "failed")
  const back = d.releases[0]?.state === "returned" ? d.releases[0] : undefined
  const alone = needsNobody(d, me) && !r?.whyNot
  const others = (r ?? d).approvers.filter((x) => x !== me.email)
  // Whoever sends it has a hand in it, so who could approve another's release does not send it.
  const mine = !r || r.submittedBy === me.email || !!r.whyNot
  const by = anyOf(who) || "an Admin"
  const untested = (alone || mine && others.length > 0) && <Button key="untested" variant="plain" disabled={busy} onClick={() => (alone ? publish.mutate(undefined) : setAsking("send"))}>{alone ? "Publish without a test run" : "Send to review without a test run"}</Button>
  const takeBack = open && open.state !== "testing" && open.submittedBy === me.email && <Button variant="normal" onClick={() => setAsking("back")}><Undo2 aria-hidden /> Take it back</Button>
  const startTest = <Button disabled={busy} onClick={() => test.mutate(undefined)}><Play aria-hidden /> {test.isPending ? "Starting..." : again ? "Test it again" : "Start a test run"}</Button>

  const says: Record<Step, [ReactNode, ReactNode?, ReactNode?]> = {
    save: ["Next: save your changes."],
    fix: [w.linked ? "Next: fix in Git what the check found, then pull." : "Next: fix what the check found.", <Button onClick={fix}>{w.linked ? "See" : "Fix"} {plural(d.problems.length, "problem")}</Button>],
    test: [again ? "The last test run failed. Next: fix it, or test it again." : `Next: try ${name} on a real Range.${size}`, startTest, d.testUnits > 0 && untested],
    let: [`Next: read its code for the Ludus server under Review, and let it in. Then ${nameOf(open?.submittedBy ?? "")} can test it.`, <Button disabled={busy} onClick={() => setAsking({ what: "let", r: open! })}><ShieldCheck aria-hidden /> Let this code in</Button>],
    code: [`Next: ${by} lets its code onto the Ludus server, as an Admin. Then you can test it.`],
    running: [solvingBy(r, unit) ? `${nameOf(solvingBy(r, unit)!)} does the exercise on the test Range now.` : "The test run is going on. This page follows it.", undefined, view !== "test-runs" && <Button variant="normal" onClick={() => show("test-runs")}>Look at it</Button>],
    solve: [`Next: do the exercise${d.testUnits > 1 ? ` of ${unit}` : ""} on your test Range, then have it graded.`, <Button disabled={grade.isPending} onClick={solved}><Check aria-hidden /> {grade.isPending ? "Grading..." : "Grade my solution"}</Button>],
    publish: [r && !r.untested && d.testUnits ? "It is tested and ready." : "It is ready.", <Button disabled={busy} onClick={() => publish.mutate(undefined)}><Send aria-hidden /> {publish.isPending ? "One moment..." : "Publish"}</Button>],
    send: [`Next: ${by} approves it.`, <Button disabled={busy} onClick={() => setAsking("send")}><Send aria-hidden /> Send to review</Button>],
    theirs: [`Next: ${by} sends it to review. Then you can approve it.`, undefined, others.length > 0 && <Button variant="plain" disabled={busy} onClick={() => setAsking("send")}>Send it for someone else to approve</Button>],
    approve: ["Next: read what changed, then publish it or send it back.", view !== "review" && <Button onClick={() => show("review")}>Read the changes</Button>, takeBack],
    others: [`Next: ${by} approves it. ${open?.makers.includes(me.email) ? "You made it, so you cannot." : `You cannot: ${open?.whyNot}.`}`, undefined, takeBack],
    nobody: [me.isAdmin ? "Someone else has to approve it, and nobody else here can." : "Someone else has to approve it, and nobody here can. Ask an Admin to invite someone, or to let people publish on their own.",
      me.isAdmin && <Button asChild><Link to="/admin/settings/forge"><Settings aria-hidden /> Let me publish on my own</Link></Button>,
      <>{me.isAdmin && <Button asChild variant="add"><Link to="/admin/people"><UserPlus aria-hidden /> Invite someone</Link></Button>}{takeBack}</>],
    approved: [open?.problem ? <>It could not go live: {open.problem}{open.triesAt && <> Guildhall tries again at {minute(open.triesAt)}.</>}</> : "It goes live once Ludus holds what it needs.",
      <Button disabled={live.isPending} onClick={() => live.mutate(open!)}><RotateCcw aria-hidden /> {live.isPending ? "Trying..." : "Try again now"}</Button>, takeBack],
    done: ["", p.kind === "course" && mayEnter(me, "teach") && <Button asChild variant="normal"><Link to={`/teach/assignments/new?course=${encodeURIComponent(p.slug)}`}>Assign it</Link></Button>, <InLibrary p={p}>View published release</InLibrary>],
    retired: ["", undefined, <InLibrary p={p}>Review retired release</InLibrary>],
  }
  const [line, main, more] = says[now]
  return (
    <section className="way main mb-4.5" aria-label="Where it stands">
      <div className="min-w-[min(100%,18rem)] flex-1">
        <p className="flex flex-wrap gap-2"><Standing p={p} /></p>
        <p className="mt-1.5 text-body [overflow-wrap:anywhere]">{seenAs(d, view === "learner")} <span className="text-muted" role="status">{line}</span></p>
        {back && <p className="mt-1.5 text-small [overflow-wrap:anywhere] whitespace-pre-wrap text-gold">It was sent back{back.reason ? `: ${back.reason}` : "."}</p>}
        {(now === "nobody" || (now === "code" || now === "others") && open!.code.length > 0) && <SwitchTo me={me} role="admin" className="mt-2.5" />}
      </div>
      {/* The main button is the last one beside the text, and the first one under it on a phone. */}
      {(main || more) && <span className="acts max-sm:flex-col max-sm:items-start sm:flex-row-reverse">{main}{more}</span>}
      {failed && !(failed instanceof ApiError && failed.message === open?.problem) && <Note tone="bad" role="alert" className="w-full">{failed.message}</Note>}

      {asking === "send" && !["others", "nobody"].includes(now) && (
        <FormWindow title="Send it to review?" line={`A reviewer reads what changed and publishes it or sends it back.${r?.untested || (!r && d.testUnits) ? " Without a passed test run they have to say why." : ""}`} action={send.isPending ? "Sending..." : "Send to review"}
          busy={send.isPending} error={send.error} onCancel={() => { send.reset(); close() }} onSubmit={(v) => send.mutate({ note: v.note, reviewer: v.reviewer })}>
          <Label htmlFor="reviewer" className="mt-3.5 mb-1.5 text-small font-semibold">Reviewer</Label>
          <select id="reviewer" name="reviewer" className="input" defaultValue="">
            <option value="">Anyone eligible</option>
            {others.map(email => <option key={email} value={email}>{email}</option>)}
          </select>
          <p className="mt-1.5 text-small text-muted">Choose who sees this under Waiting for you in the Forge. Other eligible reviewers can still act.</p>
          <Label htmlFor="submit-note" className="mt-3.5 mb-1.5 text-small font-semibold">Note for the reviewer (optional)</Label>
          <textarea id="submit-note" name="note" rows={3} maxLength={4000} className="input" placeholder="What changed, and how you tested it." />
        </FormWindow>
      )}
      {asking === "back" && open && <SendBack d={d} r={open} mine remarks={remarks} onClose={close} />}
      {typeof asking === "object" && asking?.what === "let" && (
        <ConfirmWindow title="Let this code onto the Ludus server?" action={letIn.isPending ? "Letting it in..." : own ? "Let it in and start" : "Let it in"} busy={letIn.isPending} safeFirst onConfirm={() => letIn.mutate(asking.r)} onCancel={() => { letIn.reset(); close() }}
          extra={<div className="mt-3"><CodeList code={asking.r.code} /><Replaces of={asking.r.replaces} test />{letIn.isError && <p role="alert" className="mt-3 text-small text-danger">{letIn.error.message}</p>}</div>}>
          <p>It runs there with the Proxmox credentials in reach. Read its files under Review first.</p>
        </ConfirmWindow>
      )}
      {typeof asking === "object" && asking?.what === "publish" && now !== "approved" && now !== "done" && (
        <Window title={`Publish ${p.title}?`} onClose={close} line={asking.r.whyNot ? `You cannot publish it yourself: ${asking.r.whyNot}.`
          : `Exactly ${asking.r.untested || !d.testUnits ? "what is saved now" : "what you tested"} goes live, as release ${asking.r.number}.`}>
          {asking.r.whyNot ? (
            <div className="mt-5 flex flex-wrap justify-end gap-2.5">
              <Button variant="normal" onClick={close}>Close</Button>
              {asking.r.approvers.some((x) => x !== me.email) ? <Button onClick={() => setAsking("send")}>Send it to {anyOf(asking.r.approvers.filter((x) => x !== me.email))}</Button> : <p className="w-full text-small">Nobody here can. Ask for an Admin's help.</p>}
            </div>
          ) : <>
            <Before d={d} r={asking.r} />
            <Replaces of={asking.r.replaces} />
            {!asking.r.approvers.some(email => email !== me.email) && <p className="mt-3 text-small text-muted">Peer review needs another eligible Author or Admin.</p>}
            <Approve d={d} r={asking.r} action={["Publish now", "Publishing..."]} onDone={() => { close(); show() }}>
              <Button type="button" variant="plain" onClick={close}>Cancel</Button>
              {asking.r.approvers.some(email => email !== me.email) &&
                <Button type="button" variant="normal" onClick={() => setAsking("send")}>Request peer review</Button>}
            </Approve>
          </>}
        </Window>
      )}
    </section>
  )
}

const solvingBy = (r: Release | undefined, unit = "") => r?.tests.find((t) => t.unit === unit && t.state === "solve" && !t.mine)?.by

const InLibrary = ({ p, children }: { p: Project; children: ReactNode }) => (
  <Button asChild variant="normal"><Link to={`/forge/library/${p.kind === "course" ? "courses" : "designs"}/${encodeURIComponent(p.slug)}`}>{children}</Link></Button>
)

/** Ends a release: its maker takes it back, or a reviewer sends it back with what has to change. */
export function SendBack({ d, r, mine, remarks, onClose }: { d: ProjectDetail; r: Release; mine?: boolean; remarks: Remarks; onClose: () => void }) {
  const { note, setNote, list } = remarks
  const back = useForgeAct(async () => api<Release>(step(r, "return"), { note: note.trim(), comments: await toSend(d, r, list) }), () => { remarks.clear(); onClose() })
  const verb = mine ? "Take it back" : "Send it back"
  return (
    <ConfirmWindow title={`${verb}?`} action={verb} tone="primary" busy={back.isPending} disabled={!mine && !note.trim() && !list.length} onConfirm={() => back.mutate(undefined)} onCancel={onClose}
      extra={
        <div className="mt-3">
          <Label htmlFor="back-note" className="mb-1.5 text-small font-semibold">{mine ? "Why (optional)" : list.length ? "Anything else that has to change (optional)" : "What has to change"}</Label>
          <textarea id="back-note" rows={4} maxLength={4000} value={note} onChange={(e) => setNote(e.target.value)} className="input" />
          {back.isError && <p role="alert" className="mt-2 text-small text-danger">{back.error.message}</p>}
        </div>
      }>
      <p>Release {r.number} ends here. The draft stays, and what comes next is tested and reviewed anew.{list.length > 0 && ` Your ${plural(list.length, "comment")} ${list.length === 1 ? "goes" : "go"} with it.`}</p>
    </ConfirmWindow>
  )
}
