import { useMutation } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { useState } from "react"
import { Link, useNavigate, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { ChartTeam, Organization, OrgSite, WorkRoleRequest } from "@/api/types"
import { Choice, ShowToo } from "@/components/more"
import { Button, EmptyState, Input, Label, PageHeader } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { SMALL_CARDS } from "@/shared/Art"
import { FilterLine, found } from "@/shared/Listing"
import { useKept } from "@/shared/place"
import { useAgain } from "@/shared/again"
import { useMe } from "@/shared/me"
import { below, byCategory, CategoryField, OrgSelect, RoleCard, Switch, useOrg, WithChart } from "./parts"

/** What people of an Organization can qualify in: its Work Roles and its certifications, under their categories. Everybody in
 * it sees them, and who answers for one opens it. */
export function Qualifications() {
  const me = useMe(), works = me?.viewAs ? me.viewAs !== "learner" : me?.roles.some((r) => r === "owner" || r === "trainer")
  const site = useOrg(!!works)
  return <WithChart>{(one, all, go) => <List one={one} all={all} go={go} site={site.data} />}</WithChart>
}

function List({ one, all, go, site }: { one: ChartTeam; all: ChartTeam[]; go: (id: number) => void; site?: OrgSite }) {
  const [params, setParams] = useSearchParams()
  const [old, setOld] = useKept("archived", false), [kind, setKind] = useKept("kind", ""), [under, setUnder] = useKept("category", ""), [search, setSearch] = useState("")
  const making = params.get("new") === "1"
  const make = (on: boolean) => setParams((p) => { if (on) p.set("new", "1"); else p.delete("new"); return p }, { replace: true })
  // Whoever answers for one also reads who asks for it, whether it has a trainer, and the archived ones.
  const own = site?.organizations ?? [], mine = new Map(own.flatMap((o) => o.roles).map((r) => [r.id, r]))
  const tree = below(all, one).map((o) => ({ ...o, roles: [...o.roles.map((r) => mine.get(r.id) ?? r), ...(own.find((x) => x.id === o.id)?.roles.filter((r) => r.archived) ?? [])] }))
  const roles = tree.flatMap((o) => o.roles), archived = roles.some((r) => r.archived)
  const count = (k: string) => new Set(tree.flatMap((o) => o.roles.filter((r) => !r.archived && (!k || r.kind === k)).map((r) => `${o.id} ${r.name}`))).size
  const parts = byCategory(tree, old), every = parts.flatMap(({ title, roles }) => roles.map((r) => ({ ...r, title })))
  const at = parts.some((c) => c.title === under) ? under : "" // the last page's category, where this Organization has it
  const cards = every.filter(({ title, levels: [r] }) => (!kind || r.kind === kind) && (!at || title === at) && found(search, [r.name, title, r.description]))
  return (
    <>
      <PageHeader title="Qualifications" line="A Work Role is a job somebody trains for, such as Host Analyst. A certification comes on top of one, such as Team Lead.">
        <Switch all={all} one={one} go={go} />
        {one.owner ? <Button type="button" onClick={() => make(true)}><Plus aria-hidden /> New qualification</Button> : <Button asChild variant="normal"><Link to="/qualifications">Ask for one in Learn</Link></Button>}
      </PageHeader>
      <FilterLine what="the qualifications" total={every.length} shown={cards.length} value={search} onChange={setSearch}>
        {count("certification") > 0 && [["", "All"], ["role", "Work Roles"], ["certification", "Certifications"]].map(([k, name]) => <button key={k} type="button" className="chip" aria-pressed={kind === k} onClick={() => setKind(k)}>{name}<span className="n">{count(k)}</span></button>)}
        {parts.length > 1 && (
          <select aria-label="Category" className="input w-auto max-w-full" value={at} onChange={(e) => setUnder(e.target.value)}>
            <option value="">Every category</option>
            {parts.map(({ title }) => <option key={title}>{title}</option>)}
          </select>
        )}
        {archived && <ShowToo on={old} set={setOld}>Show archived ones</ShowToo>}
      </FilterLine>
      {cards.length === 0 && (every.length
        ? <EmptyState title="No qualification fits">Choose another category, or clear the search.</EmptyState>
        : <EmptyState title="No qualification yet">{one.owner ? "Make one for each job people train for, and for what stands beside a job. People can ask for it, and its trainers answer." : "An Owner makes them."}</EmptyState>)}
      <ul className={SMALL_CARDS} aria-label="Qualifications">{cards.map(({ o, levels, title }) => <RoleCard key={levels[0].id} levels={levels} under={title} of={o.name === title ? undefined : o.name} opens={mine.has(levels[0].id)} />)}</ul>
      {making && one.owner && <New all={all.filter((o) => o.owner)} one={one} onClose={() => make(false)} />}
    </>
  )
}

function New({ all, one, onClose }: { all: Organization[]; one: Organization; onClose: () => void }) {
  const again = useAgain(), navigate = useNavigate()
  const [into, setInto] = useState(one.id)
  const [kind, setKind] = useState("role"), [levels, setLevels] = useState<number[]>([]), [category, setCategory] = useState("")
  const m = useMutation({
    mutationFn: (v: Record<string, string>) => api<{ id: number }>(`/api/org/${into}/roles`, { name: v.name, description: v.description, category, kind, levelIds: kind === "role" ? levels : [], archived: false, revision: 0 } satisfies WorkRoleRequest),
    onSuccess: ({ id }) => { again(); void navigate(`/org/qualifications/${id}`, { replace: true }) },
  })
  return (
    <FormWindow title="New qualification" line="Whoever is in the Organization can ask for it, and an Owner or a trainer answers." action={kind === "role" ? "Make Work Role" : "Make certification"} busy={m.isPending} error={m.error} onSubmit={(v) => m.mutate(v)} onCancel={onClose}>
      <fieldset className="mt-3 grid gap-2">
        <legend className="mb-1.5 text-small font-semibold">What it is</legend>
        <Choice name="kind" title="Work Role" checked={kind === "role"} onPick={() => setKind("role")}>A job, which can have proficiency levels.</Choice>
        <Choice name="kind" title="Certification" checked={kind === "certification"} onPick={() => setKind("certification")}>Something on top of a job. Somebody has it or not.</Choice>
      </fieldset>
      <Label htmlFor="role-name" className="mt-3 mb-1.5 text-small font-semibold">Name</Label>
      <Input id="role-name" name="name" required maxLength={80} autoComplete="off" placeholder={kind === "role" ? "Host Analyst" : "Team Lead"} />
      <Label htmlFor="role-about" className="mt-3 mb-1.5 text-small font-semibold">What somebody with it does</Label>
      <textarea id="role-about" name="description" rows={3} maxLength={2000} className="input" />
      <CategoryField all={all} none={kind === "certification" ? "Certifications" : (all.find((o) => o.id === into) ?? one).name} value={category} onChange={setCategory} />
      <Label htmlFor="role-in" className="mt-3 mb-1.5 text-small font-semibold">Used by</Label>
      <OrgSelect id="role-in" all={all} value={into} onChange={setInto} />
      <p className="mt-1 text-small text-muted">And by every team in it.</p>
      {kind === "role" && <Levels one={all.find((o) => o.id === into) ?? one} levels={levels} set={setLevels} />}
    </FormWindow>
  )
}

function Levels({ one, levels, set }: { one: Organization; levels: number[]; set: (l: number[]) => void }) {
  if (!one.levels.length) return null
  return (
    <fieldset className="mt-3">
      <legend className="mb-1.5 text-small font-semibold">Proficiency levels</legend>
      <div className="flex flex-wrap gap-2">
        {one.levels.map((l) => (
          <label key={l.id} className="way cursor-pointer flex-nowrap gap-2 px-3 py-1.5 has-checked:border-accent has-checked:bg-active">
            <input type="checkbox" className="size-4" checked={levels.includes(l.id)} onChange={(e) => set(e.target.checked ? [...levels, l.id] : levels.filter((x) => x !== l.id))} /> {l.name}
          </label>
        ))}
      </div>
      <p className="mt-1.5 text-small text-muted">{levels.length ? "People are in the role at one of these levels, each with its own trainers." : "None: the role is the same for everybody in it."}</p>
    </fieldset>
  )
}
