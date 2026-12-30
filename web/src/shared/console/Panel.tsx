import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowLeft, ArrowRight, ClipboardPaste, Command, Hourglass, KeyRound, Keyboard, Maximize, Minimize, RotateCw } from "lucide-react"
import { type ReactNode, type RefObject, useEffect, useId, useLayoutEffect, useRef, useState } from "react"
import { api } from "@/api/client"
import type { LearnUnit, LMSSession, Range, Status, Topology } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Button, Note, RankGem, ReadError } from "@/components/ui"
import { mayExtend } from "@/lib/countdown"
import { keep, kept } from "@/lib/kept"
import { outlineUnits, plural, unitHref } from "@/lib/course"
import { ReadingText } from "@/shared/Activity"
import { NetworkMap } from "@/shared/NetworkMap"
import { readingLinks, Units } from "@/shared/ToUnit"
import { Checks, nextStep, type OpenCourse, type useLearnCourse } from "@/shared/RangeUnit"
import { Countdown, useRankOf } from "@/shared/RangeState"
import { ConsoleWork } from "../SimulationWork"
import type { State } from "./Console"
import type { Screen } from "./screen"

type Tab = "lesson" | "checks" | "machine"

/** Beside the machine: what acts on it, then the lesson, the Checks and what there is to know of the machine, one at a time. */
export function Panel({ id, r, theirs, lesson, unread, launched, back, screen, state, copied, basic, onAgain }: {
  id: number; r?: Range; theirs: boolean; lesson?: { course: OpenCourse; u: LearnUnit }; unread?: ReturnType<typeof useLearnCourse>; launched?: LMSSession; back: { to: string; name: string }
  screen: RefObject<Screen | null>; state: State; copied: string; basic: boolean; onAgain: () => void
}) {
  const [tab, setTab] = useState<Tab>(() => (kept("console-tab") as Tab | undefined) ?? "lesson")
  const run = !theirs && r?.simulationId
  const tabs: [Tab, string][] = [...(run ? [["lesson", "Simulation"]] as [Tab,string][] : lesson ? [["lesson", "Instructions"], ["checks", `Checks (${lesson.u.checks?.length ?? 0})`]] as [Tab, string][] : []), ["machine", "Machine"]]
  const at = tabs.some(([t]) => t === tab) ? tab : tabs[0][0]
  const pick = (t: Tab) => { setTab(t); keep("console-tab", t) }
  const rankOf = useRankOf()
  const u = lesson?.u, c = lesson?.course.data
  // Opened from another LMS, nothing leads into the Course around the unit.
  const units = c && { apart: true, pages: readingLinks(c, !!launched), here: u!.key!, units: outlineUnits(c.units).map((x) => ({ key: x.key ?? "", title: x.title, to: launched || x.blocked ? undefined : unitHref(c, x, false, c.id) })) }
  // Each tab opens where it was left, as a task and its hint are read side by side.
  const box = useRef<HTMLDivElement>(null), left = useRef<Partial<Record<Tab, number>>>({})
  useLayoutEffect(() => { box.current!.scrollTop = left.current[at] ?? 0 }, [at])
  const next = lesson && !launched && !lesson.course.isError ? nextStep(lesson.course.data, lesson.u) : undefined
  return (
    <>
      <header className="grid gap-2.5 border-b bg-panel p-3">
        <div className="flex items-start gap-2.5">
          {u?.blueprint && <RankGem rank={u.blueprint.rank} small />}
          <div className="min-w-0 flex-1">
            <h2 className="text-lead leading-snug font-bold">{u?.title ?? r?.blueprint ?? "Workstation"}</h2>
            <p className="text-small text-muted">{r && <>{!u && rankOf(r) && `Rank ${rankOf(r)} · `}Range {r.number}{theirs && ` of ${r.owner}`} · </>}<span className="inline-flex items-center gap-1.5" role="status"><span className={`dot ${state === "open" ? "" : state === "over" ? "bad" : "warn"}`} aria-hidden />{state === "open" ? "Connected" : state === "over" ? "Not connected" : "Connecting"}</span></p>
          </div>
          {/* A page of its own: this one alone may run what the remote desktop is made of. */}
          <Button asChild size="sm" variant="plain" className="flex-none"><a href={back.to}><ArrowLeft aria-hidden /> {back.name}</a></Button>
        </div>
        <Tools {...{ screen, on: state === "open", onAgain }} />
        {r && <Time id={id} r={r} launched={!!launched} />}
      </header>
      <div role="tablist" data-arrows aria-label="Panel" className="console-tabs" onKeyDown={(e) => {
        const by = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0
        if (!by) return
        const to = tabs[(tabs.findIndex(([t]) => t === at) + by + tabs.length) % tabs.length][0]
        pick(to)
        document.getElementById(`tab-${to}`)?.focus()
      }}>
        {tabs.map(([t, name]) => <button key={t} type="button" role="tab" id={`tab-${t}`} aria-selected={at === t} aria-controls="console-tab" tabIndex={at === t ? 0 : -1} onClick={() => pick(t)}>{name}</button>)}
      </div>
      <div key={at} ref={box} onScroll={(e) => { left.current[at] = e.currentTarget.scrollTop }} id="console-tab" role="tabpanel" aria-labelledby={`tab-${at}`} tabIndex={0} className="min-h-0 flex-1 overflow-y-auto p-4">
        {lesson?.course.isError && at !== "machine" && <ReadError className="mb-4" what="This Course" error={lesson.course.error} onRetry={() => lesson.course.refetch()} retrying={lesson.course.isFetching} stale />}
        {unread && <ReadError className="mb-4" what="The instructions and Checks" error={unread.error} onRetry={() => unread.refetch()} retrying={unread.isFetching} />}
        {at === "lesson" && run && <ConsoleWork id={run} range={id}/>}
        {at === "lesson" && u && <Units.Provider value={units}><ReadingText title={u.title} courseId={lesson!.course.data.id} path={u.instructions ?? ""} text={u.text ?? ""} /></Units.Provider>}
        {at === "lesson" && u && <Button variant="normal" className="mt-5" onClick={() => pick("checks")}>{u.passedAt ? "See the Checks" : `Answer ${plural(u.checks?.length ?? 0, "Check")}`} <ArrowRight aria-hidden /></Button>}
        {at === "checks" && u && <Checks key={`${lesson!.course.data.id}/${u.key}`} slug={lesson!.course.data.slug} course={lesson!.course.data} u={u} lead={!next} next={next} apart gone={lesson!.course.isError} onAnswer={() => {}} onSubmitted={() => {}} />}
        {at === "machine" && <Machine {...{ id, r, screen, copied, basic, on: state === "open" }} />}
      </div>
    </>
  )
}

const whole = () => !!document.fullscreenElement

function Tools({ screen, on, onAgain }: { screen: RefObject<Screen | null>; on: boolean; onAgain: () => void }) {
  const [full, setFull] = useState(whole)
  useEffect(() => { const f = () => setFull(whole()); document.addEventListener("fullscreenchange", f); return () => document.removeEventListener("fullscreenchange", f) }, [])
  const act = (f: (s: Screen) => void) => () => { const s = screen.current; if (s) { f(s); s.focus() } }
  const turn = async () => {
    if (whole()) return document.exitFullscreen()
    await document.documentElement.requestFullscreen()
    // Where the browser lets it, keys such as Alt+Tab go to the machine too. Then Escape has to be held to leave.
    await (navigator as { keyboard?: { lock?: () => Promise<void> } }).keyboard?.lock?.().catch(() => {})
    screen.current?.focus()
  }
  return (
    <div role="toolbar" aria-label="Machine" className="console-tools">
      {document.fullscreenEnabled && <Tool icon={full ? <Minimize aria-hidden /> : <Maximize aria-hidden />} onClick={() => void turn()}>{full ? "Leave full screen" : "Full screen"}</Tool>}
      <Tool icon={<Keyboard aria-hidden />} disabled={!on} onClick={act((s) => s.ctrlAltDel())}>Ctrl+Alt+Del</Tool>
      <Tool icon={<Command aria-hidden />} disabled={!on} onClick={act((s) => s.superKey())}>Windows key</Tool>
      <Tool icon={<RotateCw aria-hidden />} onClick={onAgain}>Reconnect</Tool>
    </div>
  )
}
const Tool = ({ icon, children, ...p }: { icon: ReactNode; children: ReactNode; disabled?: boolean; onClick: () => void }) => <button type="button" {...p}>{icon}<span>{children}</span></button>

/** How long the Range is still there, and Extend. */
function Time({ id, r, launched }: { id: number; r: Range; launched: boolean }) {
  const qc = useQueryClient()
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status"), enabled: !launched }).data
  const extend = useMutation({ mutationFn: () => api<Range>(`/api/ranges/${id}/extend`, {}), onSuccess: () => { for (const k of ["ranges", "range", "learn"]) void qc.invalidateQueries({ queryKey: [k] }) } })
  if (!r.endsAt) return null
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
      <Countdown endsAt={r.endsAt} />
      {mayExtend(r, status?.usage) && <Button size="sm" variant="plain" disabled={extend.isPending} onClick={() => extend.mutate()}><Hourglass aria-hidden /> Extend</Button>}
      {extend.isError && <p role="alert" className="text-small text-danger">{extend.error.message}</p>}
    </div>
  )
}

function Machine({ id, r, screen, copied, basic, on }: { id: number; r?: Range; screen: RefObject<Screen | null>; copied: string; basic: boolean; on: boolean }) {
  const topology = useQuery({ queryKey: ["topology", id, "deployed"], queryFn: () => api<Topology>(`/api/ranges/${id}/topology`) }).data
  return (
    <>
      <Clipboard {...{ screen, copied, basic, on }} />
      {r?.login && (
        <section className="mt-6" aria-labelledby="login-title">
          <h3 id="login-title" className="section-title mb-2">Login</h3>
          <dl className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 text-small">
            <dt className="text-muted">Username</dt><dd className="font-mono [overflow-wrap:anywhere]">{r.login.username}</dd><dd><CopyButton text={r.login.username} label="Copy" /></dd>
            <dt className="text-muted">Password</dt><dd className="font-mono [overflow-wrap:anywhere]">{r.login.password}</dd><dd><CopyButton text={r.login.password} label="Copy" /></dd>
          </dl>
        </section>
      )}
      <section className="mt-6" aria-labelledby="keys-title">
        <h3 id="keys-title" className="section-title mb-2">Keys</h3>
        <p className="text-small text-muted">Keys go to the machine while its screen has the focus: click it. <kbd>Ctrl+Alt+Shift</kbd> goes from the machine to this panel and back.</p>
      </section>
      {topology && <NetworkMap vms={topology.vms} network={topology.network} live />}
    </>
  )
}

function Clipboard({ screen, copied, basic, on }: { screen: RefObject<Screen | null>; copied: string; basic: boolean; on: boolean }) {
  const id = useId()
  const [text, setText] = useState("")
  const [sent, setSent] = useState("")
  const send = async () => {
    try {
      if (basic) screen.current?.focus()
      const not = await screen.current?.send(text)
      setSent(not ? `Typed, but for ${not}: this screen takes only what is on a US keyboard.` : basic ? "Typed." : "It is on the machine's clipboard. Paste it there.")
    } catch { setSent("The machine did not take it.") }
  }
  return (
    <section aria-labelledby={id + "-title"}>
      <h3 id={id + "-title"} className="section-title mb-2">{basic ? "Type for me" : "Clipboard"}</h3>
      <label htmlFor={id} className="mb-2 block text-small text-muted">
        {basic ? "This screen has no clipboard. Write or paste text here, and Guildhall types it where the cursor is." : "Copy and paste works as usual once the browser allows it. If it does not, send text through here."}
      </label>
      <textarea id={id} rows={3} className="input font-mono" spellCheck={false} value={text} onChange={(e) => { setText(e.target.value); setSent("") }} />
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <Button size="sm" variant="normal" disabled={!on || !text} onClick={() => void send()}>{basic ? <KeyRound aria-hidden /> : <ClipboardPaste aria-hidden />} {basic ? "Type it" : "Send to the machine"}</Button>
        <span role="status" className="text-small text-muted">{sent}</span>
      </div>
      {copied && (
        <Note tone="info" className="mt-3">
          <span className="mb-1 flex items-center justify-between gap-2"><b>Copied on the machine</b><CopyButton text={copied} label="Copy" /></span>
          <pre className="max-h-32 overflow-auto font-mono text-small whitespace-pre-wrap [overflow-wrap:anywhere]">{copied}</pre>
        </Note>
      )}
    </section>
  )
}
