import { useMutation } from "@tanstack/react-query"
import { ArrowDown, ArrowUp, Pencil, Plus, Trash2, UserPlus } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { LevelsRequest, Organization, OrgFace, OrgPage, OrgSite } from "@/api/types"
import { Avatar, Badge, Button, Input, Note, PageHeader, ReadState } from "@/components/ui"
import { Window } from "@/components/Window"
import { useAgain } from "@/shared/again"
import { useLive } from "@/shared/live"
import { Examples } from "./Examples"
import { Lately } from "./Lately"
import { pathOf, PersonLink, Switch, teamPath, topOf, WithOrg } from "./parts"
import { Waits } from "./Waits"

/** What an Owner answers and looks after: who waits, who owns it, its proficiency levels and its history. */
export function Management() {
  return <WithOrg owned>{(one, site, go) => <Manage one={one} site={site} go={go} />}</WithOrg>
}

function Manage({ one, site, go }: { one: Organization; site: OrgSite; go: (id: number) => void }) {
  const all = site.organizations.filter((o) => o.owner), top = topOf(all, one)
  const page = useLive<OrgPage>(["org-page", one.id], `/api/org/${one.id}`)
  const [naming, setNaming] = useState(false)
  return (
    <>
      <PageHeader title="Management" line={`Of ${pathOf(one)}.`}><Switch all={all} one={one} go={go} /><Button asChild variant="add"><Link to={`/org/people?org=${one.id}&add=1`}><UserPlus aria-hidden /> Add people</Link></Button></PageHeader>
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,26rem)]">
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-6">
          <Waits one={one} site={site} />
          <section aria-labelledby="lately">
            <h2 id="lately" className="section-title mb-3">Lately</h2>
            <ReadState query={page} what={`history of ${pathOf(one)}`} />
            {page.data && (page.data.lately.length ? <Lately events={page.data.lately} /> : <p className="panel none">Nothing was decided yet.</p>)}
          </section>
        </div>
        <div className="grid min-w-0 gap-4 md:grid-cols-2 xl:grid-cols-1">
          <section className="panel" aria-labelledby="owners">
            <h2 id="owners" className="section-title">Owners</h2>
            {one.owners.length ? <Owners list={one.owners} team={one.id} /> : <p className="text-small text-muted">{one.within.length ? `Nobody but the Owners of ${one.within.at(-1)}.` : "Nobody yet. An Admin names the first."}</p>}
            <Button asChild variant="edit" size="sm" className="mt-3.5"><Link to={teamPath(one.id)}><Pencil aria-hidden /> Change who owns it</Link></Button>
          </section>
          <section className="panel" aria-labelledby="levels">
            <h2 id="levels" className="section-title">Proficiency levels</h2>
            <p className="mb-3 text-small text-muted">A Work Role can have several of them, or none. Every team uses those of {top.within[0] ?? top.name}.</p>
            <ol className="flex flex-wrap items-center gap-2" aria-label="Levels, the lowest first">{top.levels.map((l, i) => <li key={l.id} className="flex items-center gap-2">{i > 0 && <span aria-hidden className="text-muted">→</span>}<Badge tone="info">{l.name}</Badge></li>)}</ol>
            {top.owner && !top.parentId && <Button type="button" variant="edit" size="sm" className="mt-3.5" onClick={() => setNaming(true)}><Pencil aria-hidden /> Change the levels</Button>}
          </section>
          {!top.parentId && <Examples top={top} />}
        </div>
      </div>
      {naming && <Levels top={top} onClose={() => setNaming(false)} />}
    </>
  )
}

const OWNERS = 8 // as many as the card names; its page has all of them
/** Who owns it, each on a line of their own. */
const Owners = ({ list, team }: { list: OrgFace[]; team: number }) => (
  <ul className="grid gap-2">
    {list.slice(0, OWNERS).map((p) => <li key={p.id} className="flex min-w-0 items-center gap-2.5"><Avatar email={p.email} avatar={p.avatar} size={28} /><span className="min-w-0 [overflow-wrap:anywhere]"><PersonLink p={p} /></span></li>)}
    {list.length > OWNERS && <li><Link to={teamPath(team)} className="text-small text-accent hover:underline">and {list.length - OWNERS} more</Link></li>}
  </ul>
)

/** The proficiency levels of an Organization, in their order, with names of its own. */
function Levels({ top, onClose }: { top: Organization; onClose: () => void }) {
  const again = useAgain()
  const [list, setList] = useState(() => top.levels.map((l) => ({ ...l, key: `l${l.id}` })))
  const save = useMutation({ mutationFn: () => api(`/api/org/${top.id}/levels`, { levels: list.map(({ id, name }) => ({ id, name })) } satisfies LevelsRequest), onSuccess: () => { again(); onClose() } })
  const move = (i: number, by: number) => setList((l) => { const x = [...l]; [x[i], x[i + by]] = [x[i + by], x[i]]; return x })
  return (
    <Window title="Proficiency levels" line="The lowest first. A new name shows in every Work Role that has the level. A level that a Work Role has cannot be taken out." busy={save.isPending} onClose={onClose}>
      <form className="mt-3 grid gap-3" onSubmit={(e) => { e.preventDefault(); save.mutate() }}>
        <ol className="grid gap-2">
          {list.map((l, i) => (
            <li key={l.key} className="flex items-center gap-1.5">
              <span className="w-5 text-right text-small text-muted" aria-hidden>{i + 1}</span>
              <Input required maxLength={40} autoComplete="off" aria-label={`Level ${i + 1}`} value={l.name} onChange={(e) => setList(list.map((x) => (x.key === l.key ? { ...x, name: e.target.value } : x)))} />
              <Button type="button" variant="plain" size="icon-sm" disabled={i === 0} onClick={() => move(i, -1)}><ArrowUp aria-hidden /><span className="sr-only">Move {l.name || "it"} up</span></Button>
              <Button type="button" variant="plain" size="icon-sm" disabled={i === list.length - 1} onClick={() => move(i, 1)}><ArrowDown aria-hidden /><span className="sr-only">Move {l.name || "it"} down</span></Button>
              <Button type="button" variant="danger" size="icon-sm" onClick={() => setList(list.filter((x) => x.key !== l.key))}><Trash2 aria-hidden /><span className="sr-only">Take out {l.name || "it"}</span></Button>
            </li>
          ))}
        </ol>
        {list.length < 12 && <Button type="button" variant="add" size="sm" className="w-fit" onClick={() => setList([...list, { id: 0, name: "", key: `n${Date.now()}` }])}><Plus aria-hidden /> Add a level</Button>}
        {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
        <div className="flex justify-end gap-2"><Button type="button" variant="plain" disabled={save.isPending} onClick={onClose}>Cancel</Button><Button type="submit" disabled={save.isPending}>Save</Button></div>
      </form>
    </Window>
  )
}
