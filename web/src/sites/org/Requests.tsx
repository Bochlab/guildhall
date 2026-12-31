import { PageHeader } from "@/components/ui"
import { below, RoleCard, Switch, together, WithOrg } from "./parts"
import { Waits } from "./Waits"

/** What a trainer answers: who asks for a qualification of theirs, and those qualifications. An Owner has Management. */
export function Requests() {
  return (
    <WithOrg>{(one, site, go) => (
      <>
        <PageHeader title="Requests" line="For what you train people in."><Switch all={site.organizations} one={one} go={go} /></PageHeader>
        <div className="grid gap-6">
          <Waits one={one} site={site} />
          <section aria-labelledby="roles">
            <h2 id="roles" className="section-title mb-3">What you train</h2>
            <div className="grid gap-3.5 md:grid-cols-2 2xl:grid-cols-3">{below(site.organizations, one).flatMap((o) => together(o.roles.filter((r) => !r.archived))).map((r) => <RoleCard key={r[0].id} levels={r} />)}</div>
          </section>
        </div>
      </>
    )}</WithOrg>
  )
}
