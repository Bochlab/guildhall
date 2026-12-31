import { PageHeader } from "@/components/ui"
import { SMALL_CARDS } from "@/shared/Art"
import { below, byCategory, RoleCard, Switch, WithOrg } from "./parts"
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
            <ul className={SMALL_CARDS} aria-labelledby="roles">{byCategory(below(site.organizations, one), false).flatMap(({ title, roles }) => roles.map(({ levels }) => <RoleCard key={levels[0].id} levels={levels} under={title} />))}</ul>
          </section>
        </div>
      </>
    )}</WithOrg>
  )
}
