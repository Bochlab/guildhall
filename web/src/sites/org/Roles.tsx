import { useMutation } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { useState } from "react"
import { useNavigate, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Organization, WorkRoleRequest } from "@/api/types"
import { ShowToo } from "@/components/more"
import { Button, EmptyState, Input, Label, PageHeader } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { useKept } from "@/shared/place"
import { useAgain } from "@/shared/again"
import { below, byCategory, CategoryField, OrgSelect, RoleCard, Switch, WithOrg } from "./parts"

/** The Work Roles of an Organization, each under its category. */
export function Roles() {
  const [params, setParams] = useSearchParams()
  const [old, setOld] = useKept("archived", false)
  const making = params.get("new") === "1"
  const make = (on: boolean) => setParams((p) => { if (on) p.set("new", "1"); else p.delete("new"); return p }, { replace: true })
  return (
    <WithOrg>{(one, site, go) => {
      const all = site.organizations, tree = below(all, one), archived = tree.some((o) => o.roles.some((r) => r.archived))
      const parts = byCategory(tree, old)
      return (
        <>
          <PageHeader title="Work Roles" line="A Work Role is a job somebody trains for. It opens no site and no Course by itself, and every team below can use it.">
            <Switch all={all} one={one} go={go} />
            {one.owner && <Button type="button" onClick={() => make(true)}><Plus aria-hidden /> New Work Role</Button>}
          </PageHeader>
          {archived && <div className="mb-4"><ShowToo on={old} set={setOld}>Show archived ones</ShowToo></div>}
          {parts.length === 0 && <EmptyState title="No Work Role yet">{one.owner ? "Make one for each job people train for, such as Host Analyst. People can ask for it, and its trainers answer." : "An Owner makes them."}</EmptyState>}
          <div className="grid gap-6">
            {parts.map(({ title, roles }, i) => (
              <section key={title} aria-labelledby={`category-${i}`}>
                <h2 id={`category-${i}`} className="section-title mb-3">{title}</h2>
                <div className="grid gap-3.5 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">{roles.map(({ o, levels }) => <RoleCard key={levels[0].id} levels={levels} of={o.name === title ? undefined : o.name} />)}</div>
              </section>
            ))}
          </div>
          {making && one.owner && <NewRole all={all.filter((o) => o.owner)} one={one} onClose={() => make(false)} />}
        </>
      )
    }}</WithOrg>
  )
}

function NewRole({ all, one, onClose }: { all: Organization[]; one: Organization; onClose: () => void }) {
  const again = useAgain(), navigate = useNavigate()
  const [into, setInto] = useState(one.id)
  const [levels, setLevels] = useState<number[]>([]), [category, setCategory] = useState("")
  const m = useMutation({
    mutationFn: (v: Record<string, string>) => api<{ id: number }>(`/api/org/${into}/roles`, { name: v.name, description: v.description, category, levelIds: levels, archived: false, revision: 0 } satisfies WorkRoleRequest),
    onSuccess: ({ id }) => { again(); void navigate(`/org/roles/${id}`, { replace: true }) },
  })
  return (
    <FormWindow title="New Work Role" line="Whoever is in the Organization can ask for it, and an Owner or a trainer answers." action="Make Work Role" busy={m.isPending} error={m.error} onSubmit={(v) => m.mutate(v)} onCancel={onClose}>
      <Label htmlFor="role-name" className="mt-3 mb-1.5 text-small font-semibold">Name</Label>
      <Input id="role-name" name="name" required maxLength={80} autoComplete="off" placeholder="Host Analyst" />
      <Label htmlFor="role-about" className="mt-3 mb-1.5 text-small font-semibold">What somebody in it does</Label>
      <textarea id="role-about" name="description" rows={3} maxLength={2000} className="input" />
      <CategoryField all={all} none={(all.find((o) => o.id === into) ?? one).name} value={category} onChange={setCategory} />
      <Label htmlFor="role-in" className="mt-3 mb-1.5 text-small font-semibold">Used by</Label>
      <OrgSelect id="role-in" all={all} value={into} onChange={setInto} />
      <p className="mt-1 text-small text-muted">And by every team in it.</p>
      <Levels one={all.find((o) => o.id === into) ?? one} levels={levels} set={setLevels} />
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
