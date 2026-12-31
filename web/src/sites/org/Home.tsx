import { UserPlus } from "lucide-react"
import { Link } from "react-router"
import type { OrgPage } from "@/api/types"
import { Button, PageHeader, ReadState } from "@/components/ui"
import { people, plural } from "@/lib/course"
import { useLive } from "@/shared/live"
import { Event } from "@/shared/RoleEvent"
import { orphan, RoleRunRow, useRoleRuns } from "./RoleRuns"
import { Asking, below, pathOf, Person, RoleCard, Switch, together, WithOrg } from "./parts"

/** What waits for an Owner or a trainer, and the Organization or team at a glance. */
export function Home() {
  const runs = useRoleRuns()
  return (
    <WithOrg>{(one, site, go) => {
      const all = site.organizations, tree = below(all, one)
      const roles = together(tree.flatMap((o) => o.roles).filter((r) => !r.archived))
      const mine = new Set(all.filter((o) => o.owner).flatMap((o) => o.roles.map((r) => r.id)))
      const lost = (runs.data ?? []).filter((r) => orphan(r) && mine.has(r.roleId)), waits = site.waiting.length + lost.length
      const tops = new Set(site.waiting.map((w) => w.organizationId)).size
      return (
        <>
          <PageHeader title={one.name} line={one.owner ? `${one.within.length ? `In ${one.within.join(" / ")}. ` : ""}${people(one.people)}, ${plural(tree.length - 1, "team")}, ${plural(roles.length, "Work Role")}.` : "The Work Roles you train people for."}>
            <Switch all={all} one={one} go={go} />
            {one.owner && <Button asChild><Link to={`/org/people?org=${one.id}&invite=1`}><UserPlus aria-hidden /> Invite people</Link></Button>}
          </PageHeader>
          <div className={one.owner ? "grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,24rem)]" : "grid gap-5"}>
            <div className="grid min-w-0 gap-6">
              <section aria-labelledby="waiting">
                <h2 id="waiting" className="section-title mb-3">Waiting for you{waits > 0 && <span className="count">{waits}</span>}</h2>
                {runs.isError && <ReadState query={runs} what="Simulations of your Work Roles" />}
                {waits ? <ul className="rows">{lost.map((r) => <RoleRunRow key={`run ${r.id}`} r={r} role />)}{site.waiting.map((a) => <Asking key={`${a.roleId} ${a.person.id}`} a={a} role more={tops > 1 || a.organizationId !== one.id} />)}</ul>
                  : <p className="panel none">Nothing waits. Requests for a Work Role show here, and Simulations that nobody is left to run.</p>}
              </section>
              <section aria-labelledby="roles">
                <h2 id="roles" className="section-title mb-3">Work Roles</h2>
                {roles.length ? <div className="grid gap-3.5 md:grid-cols-2 2xl:grid-cols-3">{roles.map((r) => <RoleCard key={r[0].id} levels={r} />)}</div>
                  : <div className="panel none"><p>A Work Role is a job somebody trains for, such as Host Analyst.</p>{one.owner && <Button asChild variant="normal" size="sm"><Link to="/org/roles?new=1">Make the first one</Link></Button>}</div>}
              </section>
            </div>
            {one.owner && <Beside id={one.id} owners={<>{one.owners.length ? <ul className="grid gap-2.5">{one.owners.map((p) => <li key={p.id}><Person p={p} /></li>)}</ul> : <p className="text-small text-muted">Nobody but the Owners of {one.within.at(-1) ?? "nothing yet"}.</p>}</>} path={pathOf(one)} />}
          </div>
        </>
      )
    }}</WithOrg>
  )
}

function Beside({ id, owners, path }: { id: number; owners: React.ReactNode; path: string }) {
  const page = useLive<OrgPage>(["org-page", id], `/api/org/${id}`)
  return (
    <div className="grid min-w-0 gap-4 md:grid-cols-2 xl:grid-cols-1">
      <section className="panel" aria-labelledby="owners"><h2 id="owners" className="section-title">Owners</h2>{owners}</section>
      <section className="panel" aria-labelledby="lately">
        <h2 id="lately" className="section-title">Lately</h2>
        <ReadState query={page} what={`history of ${path}`} />
        {page.data && (page.data.lately.length ? <ul className="chk">{page.data.lately.map((e, i) => <li key={i}><Event e={e} /></li>)}</ul> : <p className="text-small text-muted">Nothing was decided yet.</p>)}
      </section>
    </div>
  )
}
