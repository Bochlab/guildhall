import { PageHeader } from "@/components/ui"
import { below, RoleCard, Switch, together, WithOrg } from "./parts"
import { Waits } from "./Waits"

/** Home of a trainer: who asks for a Work Role of theirs, and those Work Roles. An Owner's is Teams.tsx. */
export function Trainer() {
  return (
    <WithOrg>{(one, site, go) => (
      <>
        <PageHeader title={one.name} line="The Work Roles you train people for."><Switch all={site.organizations} one={one} go={go} /></PageHeader>
        <div className="grid gap-6">
          <Waits one={one} site={site} />
          <section aria-labelledby="roles">
            <h2 id="roles" className="section-title mb-3">Work Roles</h2>
            <div className="grid gap-3.5 md:grid-cols-2 2xl:grid-cols-3">{below(site.organizations, one).flatMap((o) => together(o.roles.filter((r) => !r.archived))).map((r) => <RoleCard key={r[0].id} levels={r} />)}</div>
          </section>
        </div>
      </>
    )}</WithOrg>
  )
}
