import type { Organization, OrgSite } from "@/api/types"
import { ReadState } from "@/components/ui"
import { Asking } from "./parts"
import { orphan, RoleRunRow, useRoleRuns } from "./RoleRuns"

/** What waits for whoever looks, in every Organization of theirs: Simulations nobody can run, then requests. */
export function Waits({ one, site }: { one: Organization; site: OrgSite }) {
  const runs = useRoleRuns()
  const mine = new Set(site.organizations.filter((o) => o.owner).flatMap((o) => o.roles.map((r) => r.id)))
  const lost = (runs.data ?? []).filter((r) => orphan(r) && mine.has(r.roleId)), waits = site.waiting.length + lost.length
  const tops = new Set(site.waiting.map((w) => w.organizationId)).size
  return (
    <section aria-labelledby="waiting">
      <h2 id="waiting" className="section-title mb-3">Waiting for you{waits > 0 && <span className="count">{waits}</span>}</h2>
      {runs.isError && <ReadState query={runs} what="Simulations of your Work Roles" />}
      {waits ? <ul className="rows">{lost.map((r) => <RoleRunRow key={`run ${r.id}`} r={r} role />)}{site.waiting.map((a) => <Asking key={`${a.kind} ${a.roleId} ${a.person.id}`} a={a} role more={tops > 1 || a.organizationId !== one.id} />)}</ul>
        : <p className="panel none">Nothing waits. Requests for a qualification or a Skillbook show here, who wants to be certified, and Simulations that nobody is left to run.</p>}
    </section>
  )
}
