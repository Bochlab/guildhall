import { Boxes, Network, Users } from "lucide-react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { RangesPage, ServiceHealth, Status } from "@/api/types"
import { CheckRow } from "@/components/more"
import { Button, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { local, minute } from "@/lib/format"
import { useLive } from "@/shared/live"

/** Admin: whether anything is broken, and how much room is left. */
export function Home() {
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data
  const health = useQuery({ queryKey: ["health"], queryFn: () => api<ServiceHealth>("/api/health") })
  const h = health.data
  const wrong = h ? [...h.services, ...h.work].filter((x) => x.state !== "ok") : []
  const u = status?.usage
  const ranges = useLive<RangesPage>(["ranges", "count"], "/api/ranges/page?limit=0").data?.ranges
  return (
    <>
      <PageHeader title="Admin" line="Find templates and manage Ansible roles and collections in the Range Library.">
        <Button asChild variant="primary"><Link to="/admin/library">Range Library</Link></Button>
      </PageHeader>
      <section className="panel mb-5" aria-labelledby="range-setup">
        <h2 className="section-title" id="range-setup">Set up a practice lab</h2>
        <ol className="grid gap-2 lg:grid-cols-3">
          <li><Link className="way" to={status?.ludusVersion ? "/admin/library" : "/admin/ludus"}>
            <span className="ic"><Boxes aria-hidden /></span>
            <span className="min-w-0 flex-1"><b>{status?.ludusVersion ? "Choose a VM template" : "Connect to Ludus"}</b>
              <span className="block text-small text-muted">{status?.ludusVersion ? "Use a built image or add a new one." : "Check access before choosing an image."}</span>
            </span>
          </Link></li>
          <li><Link className="way" to="/forge/ranges">
            <span className="ic"><Network aria-hidden /></span>
            <span className="min-w-0 flex-1"><b>Design a Range in the Forge</b>
              <span className="block text-small text-muted">Connect VMs, test and publish.</span>
            </span>
          </Link></li>
          <li><Link className="way" to="/teach/assignments/new">
            <span className="ic"><Users aria-hidden /></span>
            <span className="min-w-0 flex-1"><b>Assign in Teach</b>
              <span className="block text-small text-muted">Courses and Ranges appear in Learn. CTFs open in Arena.</span>
            </span>
          </Link></li>
        </ol>
      </section>
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.45fr)]">
        <section className="panel" aria-labelledby="wrong-title">
          <h2 id="wrong-title" className="section-title mb-2">Needs attention</h2>
          {health.isError && <ReadError what="The health of the services" error={health.error} onRetry={() => health.refetch()} retrying={health.isFetching} stale={!!h} className="mb-2.5" />}
          {health.isPending && <Loading what="the health of the services" />}
          {h && wrong.length === 0 && <Note tone="ok">Every service Guildhall uses answers, and nothing waits too long. Checked {minute(h.checkedAt)}.</Note>}
          <ul className="chk text-small">
            {wrong.map((x) => (
              <CheckRow key={x.name} state={x.state === "down" ? "fail" : "warn"} name={x.name}>
                <span className="block">{local(x.detail)}</span>
                {x.recovery && <span className="block text-ink">{x.recovery}</span>}
              </CheckRow>
            ))}
          </ul>
          <Link to="/admin/health" className="mt-2 inline-block text-small font-semibold text-accent hover:underline">Open Health</Link>
        </section>
        <section className="panel" aria-labelledby="room-title">
          <h2 id="room-title" className="section-title mb-2">Room</h2>
          <ul className="chk">
            <li><span>Ludus</span><span className="v">{status?.ludusVersion.split("+")[0] || (status ? (status.ludusProblem ? "not connected" : "does not answer") : "-")}</span></li>
            <li><span>RAM in use</span><span className="v">{u ? (u.serverBudgetGB ? `${u.ramUsedGB} of ${u.serverBudgetGB} GB` : `${u.ramUsedGB} GB, no Server Budget`) : "-"}</span></li>
            <li><Link to="/admin/ludus/ranges" className="font-semibold text-accent hover:underline">Everyone's Ranges</Link><span className="v">{ranges?.total ?? "-"}</span></li>
          </ul>
          <Link to="/admin/settings" className="mt-2 inline-block text-small font-semibold text-accent hover:underline">Change the limits</Link>
        </section>
      </div>
    </>
  )
}
