import { UserPlus } from "lucide-react"
import { useMutation } from "@tanstack/react-query"
import { useState } from "react"
import { useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Organization, OrgPage, OrgPerson, OrgSite, Page, RoleBrief } from "@/api/types"
import { Badge, Button, EmptyState, Label, nameOf, Note, PageHeader } from "@/components/ui"
import { InviteForm } from "@/shared/InviteForm"
import { Cell, Listing, NoCell, paged, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { usePage } from "@/shared/page"
import { Selected, useSelection, type Selection } from "@/shared/Picker"
import { useKept } from "@/shared/place"
import { Review } from "@/shared/Review"
import { ORG } from "@/shared/again"
import { below, OrgSelect, Person, Switch, topOf, WithOrg } from "./parts"

const titled = (r: Pick<RoleBrief, "name" | "level">) => (r.level ? `${r.name}, ${r.level}` : r.name)

/** The people of an Organization or team, and one thing done for several of them at once. */
export function People() {
  return <WithOrg owned>{(one, site, go) => <Inside key={one.id} one={one} site={site} go={go} />}</WithOrg>
}

function Inside({ one, site, go }: { one: Organization; site: OrgSite; go: (id: number) => void }) {
  const me = useMe()
  const [params, setParams] = useSearchParams()
  const [only, setOnly] = useKept(`only ${one.id}`, "")
  const l = usePage<OrgPerson>("org-people", `/api/org/${one.id}/people/page`, { only })
  const page = useLive<OrgPage>(["org-page", one.id], `/api/org/${one.id}`)
  const of = useSelection(`selected ${one.id}`)
  const all = site.organizations.filter((o) => o.owner), roles = below(all, one).flatMap((o) => o.roles).filter((r) => !r.archived)
  const inviting = params.get("invite") === "1"
  const invite = (on: boolean) => setParams((p) => { if (on) p.set("invite", "1"); else p.delete("invite"); return p }, { replace: true })
  const items = l.data?.items ?? [], shown = items.map((p) => p.id), counts = l.data?.counts ?? {}
  // Everybody the search and the filter find, also those the page does not show yet.
  const every = useMutation({ mutationFn: () => api<Page<OrgPerson>>(`/api/org/${one.id}/people/page?${new URLSearchParams({ search: l.search, only, limit: String(l.data?.found ?? 0) })}`), onSuccess: (p) => of.add(p.items.filter(easy)) })
  const free = items.filter((p) => easy(p) && !of.has(p.id)), found = l.data?.found ?? 0
  return (
    <>
      <PageHeader title="People" line="Belonging to an Organization changes no Class, grade or right. Tick people to do one thing for all of them.">
        <Switch all={all} one={one} go={go} />
        {!inviting && <Button type="button" variant={of.list.length ? "add" : "primary"} onClick={() => invite(true)}><UserPlus aria-hidden /> Invite people</Button>}
      </PageHeader>
      {inviting && <InviteForm org={{ id: one.id, name: one.name, classes: page.data?.classes ?? [] }} onClose={() => invite(false)} />}
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,24rem)]">
        <div className="min-w-0">
          <Listing what="people" {...paged(l)} onClear={() => setOnly("")}
            empty={<EmptyState title={`Nobody is in ${one.name} yet`} action={<Button type="button" variant="add" onClick={() => invite(true)}>Invite people</Button>}>Invite people, or add somebody from the Organization to this team.</EmptyState>}
            filters={
              <span className="flex items-center gap-2">
                <Label htmlFor="only" className="text-small font-semibold">Show</Label>
                <select id="only" className="input w-auto max-w-[min(70vw,20rem)]" value={only} onChange={(e) => { setOnly(e.target.value); l.top() }}>
                  <option value="">Everybody ({l.data?.total ?? 0})</option>
                  <option value="owners">Owners ({counts.owners ?? 0})</option>
                  <option value="trainers">Trainers ({counts.trainers ?? 0})</option>
                  <option value="asking">Asking for a qualification ({counts.asking ?? 0})</option>
                  {one.here !== one.people && <option value="here">In no team below ({counts.here ?? 0})</option>}
                  {roles.length > 0 && <optgroup label="With a qualification">{roles.map((r) => <option key={r.id} value={`role:${r.id}`}>{titled(r)}</option>)}</optgroup>}
                  {!!page.data?.classes.length && <optgroup label="Learners of a Class">{page.data.classes.map((c) => <option key={c.id} value={`class:${c.id}`}>{c.name}</option>)}</optgroup>}
                </select>
              </span>
            }>
            <div className="mb-3 flex flex-wrap items-center gap-2">
              {free.length > 0 && <Button type="button" variant="normal" size="sm" onClick={() => of.add(free)}>Select the {free.length} on this page</Button>}
              {found > items.length && <Button type="button" variant="normal" size="sm" disabled={every.isPending} onClick={() => every.mutate()}>Select all {found} found</Button>}
              {free.length > 0 && <span className="text-small text-muted">Tick Owners one by one.</span>}
              {every.isError && <Note tone="bad" role="alert">{every.error.message}</Note>}
            </div>
            <Table label="People" head={[<span key="s" className="sr-only">Selected</span>, "Person", "Teams", "Qualifications", "Classes"]}>
              {items.map((p) => <Row key={p.id} p={p} you={p.email === me?.email} of={of} />)}
            </Table>
          </Listing>
        </div>
        <div className="min-w-0 xl:sticky xl:top-[calc(var(--top)+1rem)]">
          <Selected of={of} shown={shown} empty="Nobody yet. A tick stays when you search or show others.">
            {of.list.length > 0 && <Do key={params.get("for")} one={one} all={all} roles={roles} classes={page.data?.classes ?? []} of={of} role={Number(params.get("for"))} />}
          </Selected>
        </div>
      </div>
    </>
  )
}

/** Whom a whole page selects: an Owner, and an account that is ended, are ticked one by one. */
const easy = (p: OrgPerson) => !p.owner && !p.disabled && !p.deleting

function Row({ p, you, of }: { p: OrgPerson; you: boolean; of: Selection }) {
  const active = p.roles.filter((r) => r.state === "active"), asking = p.roles.filter((r) => r.state === "requested")
  const state = p.deleting ? "Deleting" : p.disabled ? "Disabled" : p.invited ? "Invited" : !p.member ? "Only learns here" : ""
  return (
    <tr className="relative has-checked:bg-active">
      <td className="w-10 max-sm:absolute max-sm:top-4 max-sm:right-2"><input type="checkbox" className="size-4.5" aria-label={`Select ${nameOf(p.email, p.name)}, ${p.email}`} checked={of.has(p.id)} onChange={() => of.toggle(p)} /></td>
      <td className="sm:min-w-56"><Person p={p} line={<>{p.email}{you && " (you)"}</>} />{(p.owner || state) && <span className="mt-1.5 flex flex-wrap gap-1.5">{p.owner && <Badge tone="info">Owner</Badge>}{state && <Badge tone={p.disabled ? "bad" : "dim"}>{state}</Badge>}</span>}</td>
      {p.teams.length ? <Cell label="Teams">{p.teams.map((t) => t.name).join(", ")}</Cell> : <NoCell />}
      {p.roles.length + p.trains.length ? (
        <Cell label="Qualifications">
          {active.map((r) => <span key={r.id} className="block">{r.name}{r.from && <span className="text-small text-muted"> of {r.from}</span>}</span>)}
          {asking.map((r) => <span key={r.id} className="block text-gold">Asks for {r.name}</span>)}
          {p.trains.map((r) => <span key={r.id} className="block text-small text-muted">Trains {r.name}</span>)}
        </Cell>
      ) : <NoCell />}
      {p.classes.length ? <Cell label="Classes">{p.classes.map((c) => c.name).join(", ")}</Cell> : <NoCell />}
    </tr>
  )
}

const WORDS: Record<string, { pick: string; target?: "role" | "team" | "below" | "class" }> = {
  assign: { pick: "Give a qualification", target: "role" },
  join: { pick: "Add to a team", target: "below" },
  move: { pick: "Move to another team", target: "team" },
  learn: { pick: "Add to a Class", target: "class" },
  unlearn: { pick: "Take out of a Class", target: "class" },
  own: { pick: "Make Owner" },
  disown: { pick: "Owner no more" },
  remove: { pick: "Remove" },
}

/** What to do with everybody selected. It is looked at first, person by person. */
function Do({ one, all, roles, classes, of, role }: { one: Organization; all: Organization[]; roles: RoleBrief[]; classes: { id: number; name: string }[]; of: Selection; role: number }) {
  const top = topOf(all, one), teams = below(all, top).filter((o) => o.id !== one.id && o.parentId > 0), inside = below(all, one).filter((o) => o.id !== one.id)
  const above = all.filter((o) => one.within.length > 0 && !below(all, one).includes(o) && below(all, o).includes(one)).flatMap((o) => o.roles).filter((r) => !r.archived)
  const usable = [...above, ...roles]
  const [what, setWhat] = useState("assign")
  const [target, setTarget] = useState(role)
  const [looking, setLooking] = useState(false)
  const [done, setDone] = useState<number[]>([]) // they leave the selection with the window, which stands on it
  const w = WORDS[what]
  const can = (k: string) => { const t = WORDS[k].target; return t === "role" ? usable.length > 0 : t === "below" ? inside.length > 0 : t === "team" ? teams.length > 0 : t === "class" ? classes.length > 0 : true }
  const name = w.target === "role" ? usable.filter((r) => r.id === target).map(titled)[0] : w.target === "class" ? classes.find((c) => c.id === target)?.name : all.find((o) => o.id === target)?.name
  const does = ({ assign: `Put in ${name}`, join: `Add to ${name}`, move: `Move to ${name}`, learn: `Add to ${name}`, unlearn: `Take out of ${name}`, own: `Make Owner of ${one.name}`, disown: `Owner of ${one.name} no more`, remove: `Remove from ${one.name}` } as Record<string, string>)[what]
  return (
    <div className="mt-4 grid gap-3 border-t border-line pt-4">
      <div>
        <Label htmlFor="do" className="mb-1.5 text-small font-semibold">What to do</Label>
        <select id="do" className="input" value={what} onChange={(e) => { setWhat(e.target.value); setTarget(0) }}>
          {Object.keys(WORDS).filter(can).map((k) => <option key={k} value={k}>{k === "remove" ? `Remove from ${one.name}` : WORDS[k].pick}</option>)}
        </select>
      </div>
      {w.target && (
        <div>
          <Label htmlFor="target" className="mb-1.5 text-small font-semibold">{w.target === "role" ? "Qualification" : w.target === "class" ? "Class" : "Team"}</Label>
          {w.target === "role" || w.target === "class" ? (
            <select id="target" className="input" value={target} onChange={(e) => setTarget(Number(e.target.value))}>
              <option value={0}>Choose one</option>
              {(w.target === "role" ? usable.map((r) => ({ id: r.id, name: titled(r) })) : classes).map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
            </select>
          ) : <OrgSelect id="target" all={w.target === "below" ? inside : teams} value={target} onChange={setTarget} none="Choose one" />}
        </div>
      )}
      <Button type="button" variant={what === "remove" || what === "disown" ? "danger" : "primary"} disabled={!!w.target && !target} onClick={() => setLooking(true)}>See what changes</Button>
      {looking && (
        <Review title={does} action={`${({ assign: "Put in the role:", join: "Add", move: "Move", learn: "Add", unlearn: "Take out", own: "Make Owner:", disown: "Take it from", remove: "Remove" } as Record<string, string>)[what]}`}
          line={what === "remove" ? "Their Classes, seats, grades and what they have in other Organizations stay. Their qualifications here end, and the record stays." : what === "own" ? "An Owner runs it and every team in it: people, Work Roles and Classes." : what === "learn" ? "Joining a Class gives them what is assigned to it. A Simulation already scheduled keeps the people it was scheduled for." : undefined}
          url={`/api/org/${one.id}/people`} req={{ do: what, targetId: target }} chosen={of.ids} reason={what === "assign" ? "Why, if it should stay in the record" : undefined} refresh={ORG}
          onDone={(ids) => setDone([...done, ...ids])} onClose={() => { setLooking(false); if (done.length) of.drop(done); setDone([]) }} />
      )}
    </div>
  )
}
