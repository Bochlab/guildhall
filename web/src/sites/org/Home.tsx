import { Crown } from "lucide-react"
import { lazy, Suspense, useCallback, useMemo } from "react"
import { Link } from "react-router"
import type { ChartPerson, ChartTeam, Waiting } from "@/api/types"
import { Avatar, Button, EmptyState, Loading, nameOf, Note, PageHeader } from "@/components/ui"
import { people, plural } from "@/lib/course"
import { Cell, NoCell, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { below, Certified, Level, Num, PersonLink, rolesIn, standing, Switch, TeamCell, topOf, WithChart } from "./parts"

const OrgChart = lazy(() => import("./OrgChart"))

/** Home of Org, for everybody in it: the whole Organization as a chart and a table, who is where, in which Work Role, how
 * far, and with which certifications. Nothing is changed here: that is Management. */
export function Home() {
  return <WithChart>{(one, all, go) => <Whole one={one} all={all} go={go} />}</WithChart>
}

function Whole({ one, all, go }: { one: ChartTeam; all: ChartTeam[]; go: (id: number) => void }) {
  const top = topOf(all, one) as ChartTeam, tops = all.filter((o) => !o.parentId)
  const tree = useMemo(() => below(all, top) as ChartTeam[], [all, top])
  const works = useMe()?.roles.some((r) => r === "owner" || r === "trainer")
  const waits = useLive<Waiting>(["waiting"], "/api/waiting", { enabled: !!works }).data?.org ?? 0
  const pick = useCallback((id: number) => go(id), []) // go only sets the address
  return (
    <>
      <PageHeader title={top.name} line={<>{top.description && <span className="block">{top.description}</span>}<span className="block">{people(top.people)}, {plural(tree.length - 1, "team")}, {plural(tree.reduce((n, o) => n + rolesIn(o), 0), "qualification")}.</span></>}>
        <Switch all={tops} one={top} go={go} />
      </PageHeader>
      {works && waits > 0 && <Note tone="warn" className="mb-4"><b>{waits} {waits === 1 ? "thing waits" : "things wait"} for your answer.</b> <Link to="/org/manage" className="font-semibold underline">Answer</Link></Note>}
      {top.owner && tree.length === 1 && !rolesIn(top) && (
        <div className="mb-5"><EmptyState art="/art/empty-people.png" title="Nothing is set up here yet" action={<><Button asChild><Link to={`/org/manage?org=${top.id}&examples=1`}>Add examples</Link></Button><Button asChild variant="normal"><Link to={`/org/teams?org=${top.id}`}>Make your own teams</Link></Button></>}>
          Start with example teams, to see how Work Roles, training and a Skillbook belong together. You can change them, and remove them again.
        </EmptyState></div>
      )}
      <div className="grid gap-5">
        <section aria-labelledby="chart" className="max-lg:hidden">
          <h2 id="chart" className="section-title mb-3">At a glance</h2>
          <Suspense fallback={<Loading what="the drawing" />}><OrgChart all={tree} root={top} on={one.id} pick={pick} /></Suspense>
        </section>
        <section aria-labelledby="teams">
          <h2 id="teams" className="section-title mb-3">Who is where</h2>
          <Table label="Teams" head={["Team", "People here", "With teams below", "Qualifications", "Who is right there"]} nums={["People here", "With teams below", "Qualifications"]}>
            {tree.map((o) => (
              <tr key={o.id}>
                <td><TeamCell t={o} top={top}>{o.owners.length > 0 && <span className="mt-0.5 flex items-start gap-1.5 text-small"><Crown className="mt-0.5 size-3.5 flex-none text-gold" aria-hidden /><span><span className="text-gold">{o.owners.length === 1 ? "Owner" : "Owners"}</span> {o.owners.map((p) => nameOf(p.email, p.name)).join(", ")}</span></span>}</TeamCell></td>
                <Cell label="People here" num><Num n={o.here} tone="text-green" /></Cell>
                <Cell label="With teams below" num><Num n={o.people} tone="text-blue" /></Cell>
                <Cell label="Qualifications" num><Num n={rolesIn(o)} tone="text-violet" /></Cell>
                {o.right.length ? <Cell label="Right there"><Faces list={o.right} levels={o.levels.length} /></Cell> : <NoCell />}
              </tr>
            ))}
          </Table>
        </section>
      </div>
    </>
  )
}

/** Who that is: a few faces with their names and qualifications, and how many more. */
function Faces({ list, levels }: { list: ChartPerson[]; levels: number }) {
  return (
    <span className="flex min-w-0 flex-wrap items-start gap-x-5 gap-y-2 text-small">
      {list.slice(0, 8).map((p) => {
        const { roles, certifications } = standing(p)
        return (
          <span key={p.id} className="flex min-w-0 items-start gap-2">
            <Avatar email={p.email} avatar={p.avatar} size={26} />
            <span className="min-w-0"><span className="block"><PersonLink p={p} /></span>
              {roles.map((r) => <span key={r.id} className="flex flex-wrap items-center gap-x-2 text-count text-muted">{r.name}{r.level && <Level name={r.level} rank={r.rank} of={levels} />}</span>)}
              {certifications.length > 0 && <Certified list={certifications} />}
            </span>
          </span>
        )
      })}
      {list.length > 8 && <span className="text-muted">and {list.length - 8} more</span>}
    </span>
  )
}
