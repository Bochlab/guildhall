import { useQuery } from "@tanstack/react-query"
import { Trash2 } from "lucide-react"
import { useState } from "react"
import { useParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Assignment, ClassProgress, Range } from "@/api/types"
import { Button, EmptyState, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { minute } from "@/lib/format"
import { useLive } from "@/shared/live"
import { Coming } from "@/shared/Coming"
import { DestroyWindow, Log } from "@/shared/Range"
import { Countdown, QueuePlace, StateBadge } from "@/shared/RangeState"
import { type Step, useTrail } from "@/shared/trail"
import { useMe } from "@/shared/me"

/** A Range of someone on an Assignment. */
export function AssignmentRange() {
  const { id = "" } = useParams()
  const a = useQuery({ queryKey: ["assignments", id], queryFn: () => api<Assignment>(`/api/assignments/${encodeURIComponent(id)}`) }).data
  return <HeldRange above={{ name: a?.title ?? "Assignment", to: `/teach/assignments/${id}` }} />
}

/** A Range of someone in a Class. */
export function ClassRange() {
  const id = Number(useParams().id)
  const c = useQuery({ queryKey: ["class-progress", id], queryFn: () => api<ClassProgress>(`/api/classes/${id}/progress`) }).data
  return <HeldRange above={{ name: c?.name ?? "Class", to: `/teach/classes/${id}` }} />
}

/** What went wrong with a learner's Range and the way to a new one. Every way into the Range stays its owner's. */
function HeldRange({ above }: { above: Step }) {
  const { range = "" } = useParams()
  const me = useMe()
  const one = useLive<Range>(["range", range], `/api/ranges/${encodeURIComponent(range)}`)
  const [asking, setAsking] = useState(false)
  const [destroyed, setDestroyed] = useState(false) // from here; else a Range that cannot be read may also have left their reach
  const r = one.data
  const gone = one.error instanceof ApiError && one.error.status === 404
  const name = r && nameOf(r.owner)
  const title = name ? `${name}'s Range` : "Range"
  useTrail(above, title)
  if (!r || gone) {
    return (
      <>
        <PageHeader title={title} line="Its state, its deploy log, and the way to start it over." />
        {gone ? <EmptyState small title="This Range is gone">{destroyed || r?.state === "destroying" ? `${name} can launch again.` : "It was destroyed, or you no longer look after it."}</EmptyState>
          : one.isError ? <ReadError what="The Range" error={one.error} onRetry={() => one.refetch()} retrying={one.isFetching} /> : <Loading what="the Range" />}
      </>
    )
  }
  const failed = r.state === "failed"
  const leaving = r.state === "destroying"
  const destroy = (
    <Button variant="normal" className="enabled:text-danger" disabled={one.isError} onClick={() => setAsking(true)}>
      <Trash2 aria-hidden /> {r.state === "queued" ? "Take out of the Launch Queue" : "Destroy"}
    </Button>
  )
  return (
    <>
      <PageHeader title={title} line={r.course ? `${r.unitTitle ?? "Range Unit"}, in ${r.courseTitle || r.course}.` : "Launched by itself, for no Course."} />
      {one.isError && <ReadError what="The Range" error={one.error} onRetry={() => one.refetch()} retrying={one.isFetching} stale className="mb-4" />}
      <section className="panel" aria-labelledby="range-title">
        <div className="mb-3 flex items-center gap-3">
          <h2 id="range-title" className="min-w-0 flex-1 text-lead font-bold">{r.blueprint} <span className="text-small font-normal text-muted">v{r.blueprintVersion}</span></h2>
          <StateBadge state={r.state} />
        </div>
        <dl className="mb-3 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-small">
          <dt className="text-muted">Held by</dt><dd className="[overflow-wrap:anywhere]">{r.owner}</dd>
          <dt className="text-muted">In this state since</dt><dd>{minute(r.since)}</dd>
          <dt className="text-muted">Launched</dt><dd>{minute(r.createdAt)}</dd>
        </dl>
        <div className="mb-3 flex flex-wrap items-center gap-3 empty:hidden">
          <QueuePlace r={r} />
          {!leaving && r.endsAt && <Countdown endsAt={r.endsAt} />}
        </div>
        <div className="mb-3 max-w-xl empty:hidden"><Coming r={r} /></div>
        {(r.error || failed) && (
          <Note tone="bad" className="mb-3">
            <b className="block">{failed ? "Why it failed" : "What it says"}</b>
            {r.error || "Ludus gave no reason. The deploy log below may say more."}
            {r.why && <span className="mt-1 block font-mono [overflow-wrap:anywhere]">{r.why}</span>}
            {failed && <span className="mt-1 block">Destroy it, and {name} can launch again. If it fails again, its Range design needs a look.</span>}
          </Note>
        )}
        {leaving && <Note tone="info" className="mb-3">Guildhall is removing it. Once it is gone, {name} can launch again.</Note>}
        {failed && destroy}
        {r.state !== "queued" && <>
          <h3 className="section-title mt-5 mb-1.5">Deploy log</h3>
          <p className="mb-2 text-small text-muted">It can hold flags and logins, so learners never see it.</p>
          <Log id={r.id} />
        </>}
        {!failed && !leaving && <div className="mt-4 border-t pt-3">{destroy}</div>}
      </section>
      {asking && <DestroyWindow r={r} other={me?.email !== r.owner} onClose={(done) => { setAsking(false); if (done) setDestroyed(true) }} locked={one.isError} />}
    </>
  )
}
