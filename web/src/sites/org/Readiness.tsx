import { Download, LayoutGrid, Network, Table2 } from "lucide-react"
import { lazy, Suspense, useState, useSyncExternalStore } from "react"
import { Link } from "react-router"
import type { PersonStanding, Readiness as Ready, ReadyRole, ReadyTeam } from "@/api/types"
import { Views } from "@/components/more"
import { Button, EmptyState, Loading, PageHeader, ReadState } from "@/components/ui"
import { plural } from "@/lib/course"
import { day } from "@/lib/format"
import { keep, kept } from "@/lib/kept"
import { titleOf } from "@/lib/roles"
import { Cell, Listing, paged, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { usePage } from "@/shared/page"
import { useKept } from "@/shared/place"
import { HowFar, STAGE } from "@/shared/Standing"
import { Level, Person, Switch, wayPath, WithChart } from "./parts"
import { ReadyBoard } from "./ReadyBoard"
import { ReadyCards } from "./ReadyCards"
import type { View } from "./ready"

const ReadyMap = lazy(() => import("./ReadyMap"))

/** Whether each team has the people it needs: how many are ready in each qualification, on the way and missing. Everybody in
 * the Organization reads the sums. Its Owners also set what each team needs, and see who is how far. */
export function Readiness() {
  const [view, setView] = useState<Name>(() => { const was = kept("readiness"); return isView(was) ? was : "cards" })
  return <WithChart>{(one, all, go) => (
    <>
      <PageHeader title="Readiness" line={`Does ${one.name} have the people it needs?`}>
        <div className="page-views max-sm:w-full"><Views all={VIEWS} on={view} onPick={(v) => { setView(v); keep("readiness", v) }} /></div>
        <Switch all={all} one={one} go={go} />
      </PageHeader>
      <Of key={one.id} view={view} id={one.id} owner={one.owner} levels={one.levels.length} />
    </>
  )}</WithChart>
}

const VIEWS = { cards: [LayoutGrid, "Cards"], board: [Table2, "Board"], map: [Network, "Team map"] } as const
type Name = keyof typeof VIEWS
const isView = (s?: string): s is Name => !!s && s in VIEWS
const WIDE = "(min-width: 64rem)"
const onWide = (change: () => void) => { const m = matchMedia(WIDE); m.addEventListener("change", change); return () => m.removeEventListener("change", change) }

function Of({ view, id, owner, levels }: { view: Name; id: number; owner: boolean; levels: number }) {
  const r = useLive<Ready>(["readiness", id], `/api/org/${id}/readiness`)
  const wide = useSyncExternalStore(onWide, () => matchMedia(WIDE).matches, () => true)
  const v: View | undefined = r.data && { data: r.data, owner, levels }
  return (
    <>
      <ReadState query={r} what="readiness" />
      {v && (!v.data.roles.length || !v.data.teams.length ? <EmptyState title="Nothing to count yet">{owner ? "Put people in a qualification, and it shows here who is ready. Then say how many each team needs." : "Once people have a qualification, it shows here how many are ready."}</EmptyState> : (
        <>
          {view === "cards" ? <ReadyCards v={v} /> : view === "board" ? <ReadyBoard v={v} wide={wide} /> : <Suspense fallback={<Loading what="the drawing" />}><ReadyMap v={v} wide={wide} /></Suspense>}
          <p className="mt-3.5 text-small text-muted">Ready means certified, or for a qualification without a Skillbook, done with its training. A level counts for itself. What a team needs blocks nothing.</p>
          {owner && <div className="mt-7"><Who id={id} roles={v.data.roles} teams={v.data.teams.slice(1)} levels={levels} /></div>}
        </>
      ))}
    </>
  )
}

const QUIET = [14, 30, 90]

/** Who is how far, whoever waits longest first, for the Owners. */
function Who({ id, roles, teams, levels }: { id: number; roles: ReadyRole[]; teams: ReadyTeam[]; levels: number }) {
  const [stage, setStage] = useKept("stage", ""), [role, setRole] = useKept("who-role", 0), [team, setTeam] = useKept("who-team", 0), [quiet, setQuiet] = useKept("quiet", 0)
  const only = [stage && `stage:${stage}`, role && `role:${role}`, team && `team:${team}`, quiet && `quiet:${quiet}`].filter(Boolean).join(",")
  const page = usePage<PersonStanding>(["readiness", String(id), "who"], `/api/org/${id}/standings/page`, { only })
  const now = new Date(), file = `/api/org/${id}/standings/file?${new URLSearchParams({ ...(page.search.trim() && { search: page.search.trim() }), ...(only && { only }) })}`
  const pick = (label: string, value: number | string, set: (v: string) => void, options: [number | string, string][]) => (
    <select aria-label={label} className="input w-auto max-w-full" value={value} onChange={(e) => { set(e.target.value); page.top() }}>{options.map(([v, name]) => <option key={v} value={v}>{name}</option>)}</select>
  )
  return (
    <section aria-labelledby="who">
      <h2 id="who" className="section-title mb-3">Who is how far</h2>
      <Listing what="people" {...paged(page)} onClear={() => { setStage(""); setRole(0); setTeam(0); setQuiet(0) }} empty={<p className="panel none">Nobody has a qualification yet.</p>}
        filters={<>
          {pick("Stage", stage, setStage, [["", "Every stage"], ...Object.entries(STAGE).map(([k, [, word]]): [string, string] => [k, `${word} (${page.data?.counts?.[`stage:${k}`] ?? 0})`])])}
          {roles.length > 1 && pick("Qualification", role, (v) => setRole(Number(v)), [[0, "Every qualification"], ...roles.map((r): [number, string] => [r.id, titleOf(r)])])}
          {teams.length > 0 && pick("Team", team, (v) => setTeam(Number(v)), [[0, "Every team"], ...teams.map((t): [number, string] => [t.id, t.name])])}
          {pick("Nothing happened for", quiet, (v) => setQuiet(Number(v)), [[0, "However long"], ...QUIET.map((n): [number, string] => [n, `Nothing for ${n} days`])])}
        </>}
        after={<Button asChild variant="normal"><a href={file} download><Download aria-hidden /> Export</a></Button>}>
        <Table label="Who is how far" head={["Person", "Qualification", "Team", "How far", "Nothing new for", null]}>
          {page.data?.items.map((p) => (
            <tr key={`${p.role.id} ${p.id}`}>
              <td className="sm:min-w-56"><Person p={p} opens /></td>
              <Cell label="Qualification"><span className="flex flex-wrap items-center gap-x-2">{p.role.name}{p.role.level && <Level name={p.role.level} rank={p.role.rank} of={levels} />}</span></Cell>
              <Cell label="Team">{p.teams.length ? p.teams.map((t) => <span key={t.id} className="block">{t.name}</span>) : <span className="text-muted">-</span>}</Cell>
              <Cell label="How far"><HowFar s={p.standing} of={p.name || p.email} /></Cell>
              <Cell label="Nothing new for">{p.standing.stage === "certified" ? <span className="text-muted">Done</span> : <>{plural(Math.max(0, Math.floor((now.getTime() - Date.parse(p.since)) / 864e5)), "day")}<span className="block text-small text-muted">since {day(p.since)}</span></>}</Cell>
              <td><span className="flex justify-end max-sm:justify-start"><Button asChild variant="normal" size="sm"><Link to={wayPath(p.role.id, p.id)}>Open<span className="sr-only"> {p.name || p.email}, {titleOf(p.role)}</span></Link></Button></span></td>
            </tr>
          ))}
        </Table>
      </Listing>
    </section>
  )
}
