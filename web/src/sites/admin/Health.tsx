import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { RefreshCw } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { HealthAction, ServiceCheck, ServiceHealth, WorkCheck } from "@/api/types"
import { Badge, Button, CheckRow, EmptyState, Note, PageHeader, type Tone } from "@/components/ui"
import { local, minute, waited } from "@/lib/format"
import { plural } from "@/lib/course"

export const HEALTH_LINE = "Whether Guildhall and the services it needs work, and what waits on them."

/** Each state's icon, badge tone and word. Degraded answers with a part wrong; down does not answer. */
const STATE: Record<string, { row: "ok" | "warn" | "fail"; tone: Tone; word: string }> = {
  ok: { row: "ok", tone: "ok", word: "OK" },
  degraded: { row: "warn", tone: "warn", word: "Degraded" },
  down: { row: "fail", tone: "bad", word: "Down" },
}
const stateOf = (s: string) => STATE[s] ?? STATE.down

/** What each recovery action's button says. */
const ACTION: Record<string, string> = { grades: "Grade again" }

export function Health() {
  const [details, setDetails] = useState(false)
  const qc = useQueryClient()
  // It asks other services, whose trouble nothing here is told of: read again while the page is looked at.
  const health = useQuery({ queryKey: ["health"], queryFn: () => api<ServiceHealth>("/api/health"), refetchInterval: 30_000 })
  const run = useMutation({
    mutationFn: (action: string) => api<HealthAction>(`/api/health/${action}`, {}),
    onSettled: () => qc.invalidateQueries({ queryKey: ["health"] }),
  })
  const h = health.data
  const services = h?.services.filter((s) => s.state !== "ok").length ?? 0
  const work = h?.work.filter((w) => w.state !== "ok").length ?? 0
  const down = !!h && [...h.services, ...h.work].some((x) => x.state === "down")
  // After a failed read the rows are the last good ones: no current-state wording and no actions on them.
  const stale = health.isError

  return (
    <>
      <PageHeader title="Health" line={HEALTH_LINE}>
        <Button onClick={() => health.refetch()} disabled={health.isFetching}>
          <RefreshCw aria-hidden className={health.isFetching ? "animate-spin" : ""} /> Check again
        </Button>
      </PageHeader>
      {health.isError && (
        <div role="alert"><EmptyState art="/art/no-signal.png" title="Cannot read the health of the services">
          {health.error.message} Check again above reads it once more.
        </EmptyState></div>
      )}
      {h && (
        <>
          <div role="status" className="mb-4">
            {stale ? (
              <Note tone="warn">These rows are from the last good read, at {minute(h.checkedAt)}, and may be out of date.</Note>
            ) : services + work > 0 ? (
              <Note tone={down ? "bad" : "warn"}>
                <b>{[services && plural(services, "service"), work && `${work} kind${work === 1 ? "" : "s"} of work`].filter(Boolean).join(" and ")} {services + work === 1 ? "needs" : "need"} attention.</b>{" "}
                Each row says what to do. Checked {minute(h.checkedAt)}.
              </Note>
            ) : (
              <Note tone="ok">Every service Guildhall uses answers, and nothing waits too long. Checked {minute(h.checkedAt)}.</Note>
            )}
          </div>
          {run.isSuccess && !stale && <Note tone="info" role="status" className="mb-4">Queued {plural(run.data.queued, "job")} for {h.work.find((w) => w.action === run.variables)?.name ?? "the work you ran"}. Check again in a moment.</Note>}
          {run.isError && <Note tone="bad" role="alert" className="mb-4">{run.error.message}</Note>}
          <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
            <section className="panel" aria-labelledby="services-h">
              <h2 id="services-h" className="section-title mb-2">Services</h2>
              <p className="mb-1 text-small text-muted">
                Each is checked at once, within 3 s. <Link to="/admin/ludus" className="text-accent hover:underline">Ludus</Link> has Ludus in detail.
              </p>
              <label className="inline-flex items-center gap-2 py-1.5 text-small">
                <input type="checkbox" checked={details} onChange={(e) => setDetails(e.target.checked)} /> Show details for passing checks
              </label>
              <ul className="chk text-small">
                {h.services.map((s) => <ServiceRow key={s.name} s={s} details={details} />)}
              </ul>
            </section>
            <section className="panel" aria-labelledby="work-h">
              <h2 id="work-h" className="section-title mb-2">Work</h2>
              <p className="mb-1 text-small text-muted">Totals of what Guildhall does in the background, and the oldest wait.</p>
              <ul className="chk text-small">
                {h.work.map((w) => <WorkRow key={w.name} w={w} busy={run.isPending} stale={stale} onRun={(a) => run.mutate(a)} />)}
              </ul>
            </section>
          </div>
        </>
      )}
    </>
  )
}

function ServiceRow({ s, details }: { s: ServiceCheck; details: boolean }) {
  const st = stateOf(s.state)
  const detail = local(s.detail)
  return (
    <CheckRow state={st.row} name={s.name} value={<span className="inline-flex items-center gap-2">{st.row !== "ok" && <Badge tone={st.tone}>{st.word}</Badge>}{s.value !== st.word.toLowerCase() && <span>{local(s.value)}</span>}</span>}>
      {s.state === "ok" ? <span className={details ? "" : "sr-only"}>{detail}</span> : (
        <>
          <span className="block">{detail}</span>
          {s.recovery && <span className="block text-ink">{s.recovery}</span>}
        </>
      )}
    </CheckRow>
  )
}

function WorkRow({ w, busy, stale, onRun }: { w: WorkCheck; busy: boolean; stale: boolean; onRun: (action: string) => void }) {
  const st = stateOf(w.state)
  const counts = w.counts.map((c) => `${c.value} ${c.name}`).join(" · ")
  const quiet = w.state === "ok" && w.counts.every((c) => c.value === 0)
  return (
    <CheckRow state={st.row} name={w.name} value={<span className="inline-flex items-center gap-2">{st.row !== "ok" && <Badge tone={st.tone}>{st.word}</Badge>}<span>{counts}</span></span>}>
      {w.oldestSeconds > 0 && <span className="block">oldest waited {waited(w.oldestSeconds)}</span>}
      {quiet ? <span className="sr-only">{local(w.detail)}</span> : (
        <>
          <span className="block">{local(w.detail)}</span>
          {w.recovery && <span className="block text-ink">{w.recovery}</span>}
          {w.action && !stale && (
            <Button variant="normal" size="sm" className="mt-1.5" disabled={busy} onClick={() => onRun(w.action)}>
              {ACTION[w.action]}<span className="sr-only"> for {w.name}</span>
            </Button>
          )}
        </>
      )}
    </CheckRow>
  )
}
