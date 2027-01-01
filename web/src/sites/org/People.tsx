import { UserPlus } from "lucide-react"
import { useMutation } from "@tanstack/react-query"
import { type ReactNode, useState } from "react"
import { useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Organization, OrgPage, OrgPerson, OrgSite, Page } from "@/api/types"
import { Badge, Button, EmptyState, Label, nameOf, Note, PageHeader } from "@/components/ui"
import { people } from "@/lib/course"
import { titleOf } from "@/lib/roles"
import { Cell, Listing, NoCell, paged, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { usePage } from "@/shared/page"
import { Selected, useSelection, type Selection } from "@/shared/Picker"
import { useKept } from "@/shared/place"
import { Review } from "@/shared/Review"
import { ORG } from "@/shared/again"
import { AddPeople, Outcome, RoleSelect, roleIn, useSaid, useSeveral } from "./change"
import { below, OrgSelect, Person, Switch, topOf, WithOrg } from "./parts"
import { GONE } from "./Team"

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
  const adding = params.get("add") === "1", [said, say] = useSaid()
  const add = (on: boolean) => setParams((p) => { if (on) p.set("add", "1"); else p.delete("add"); return p }, { replace: true })
  const items = l.data?.items ?? [], shown = items.map((p) => p.id), counts = l.data?.counts ?? {}
  // Everybody the search and the filter find, also those the page does not show yet.
  const every = useMutation({ mutationFn: () => api<Page<OrgPerson>>(`/api/org/${one.id}/people/page?${new URLSearchParams({ search: l.search, only, limit: String(l.data?.found ?? 0) })}`), onSuccess: (p) => of.add(p.items.filter(easy)) })
  const free = items.filter((p) => easy(p) && !of.has(p.id)), found = l.data?.found ?? 0
  return (
    <>
      <PageHeader title="People" line="Open somebody to see and change their teams, qualifications and Classes. Tick several to do one thing for all of them.">
        <Switch all={all} one={one} go={go} />
        <Button type="button" variant={of.list.length ? "add" : "primary"} onClick={() => add(true)}><UserPlus aria-hidden /> Add people</Button>
      </PageHeader>
      {said}
      {adding && <AddPeople all={all} into={one} onDone={say} onClose={() => add(false)} />}
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,24rem)]">
        <div className="min-w-0">
          <Listing what="people" {...paged(l)} onClear={() => setOnly("")}
            empty={<EmptyState title={`Nobody is in ${one.name} yet`} action={<Button type="button" variant="add" onClick={() => add(true)}>Add people</Button>}>Add somebody who has an account, or invite new people by a link.</EmptyState>}
            filters={
              <span className="flex items-center gap-2">
                <Label htmlFor="only" className="text-small font-semibold">Show</Label>
                <select id="only" className="input w-auto max-w-[min(70vw,20rem)]" value={only} onChange={(e) => { setOnly(e.target.value); l.top() }}>
                  <option value="">Everybody ({l.data?.total ?? 0})</option>
                  <option value="owners">Owners ({counts.owners ?? 0})</option>
                  <option value="trainers">Trainers ({counts.trainers ?? 0})</option>
                  <option value="asking">Asking for a qualification ({counts.asking ?? 0})</option>
                  {one.here !== one.people && <option value="here">In no team below ({counts.here ?? 0})</option>}
                  {roles.length > 0 && <optgroup label="With a qualification">{roles.map((r) => <option key={r.id} value={`role:${r.id}`}>{titleOf(r)}</option>)}</optgroup>}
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
            {of.list.length > 0 && <Do one={one} all={all} classes={page.data?.classes ?? []} of={of} say={say} />}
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
      <td className="sm:min-w-56"><Person p={p} opens line={<>{p.email}{you && " (you)"}</>} />{(p.owner || state) && <span className="mt-1.5 flex flex-wrap gap-1.5">{p.owner && <Badge tone="info">Owner</Badge>}{state && <Badge tone={p.disabled ? "bad" : "dim"}>{state}</Badge>}</span>}</td>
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

const WORDS: Record<string, { pick: string; target?: "role" | "team" | "below" | "class"; now?: string }> = {
  assign: { pick: "Give a qualification", target: "role", now: "Give it to" },
  join: { pick: "Add to a team", target: "below", now: "Add" },
  learn: { pick: "Add to a Class", target: "class", now: "Add" },
  move: { pick: "Move to another team", target: "team" },
  unlearn: { pick: "Take out of a Class", target: "class" },
  own: { pick: "Make Owner" },
  disown: { pick: "Owner no more" },
  remove: { pick: "Remove" },
}

/** What to do with everybody selected. What gives somebody something is done at one press. What takes something away is
 * looked at first, person by person. */
function Do({ one, all, classes, of, say }: { one: Organization; all: Organization[]; classes: { id: number; name: string }[]; of: Selection; say: (said: ReactNode) => void }) {
  const top = topOf(all, one), near = below(all, top), teams = near.filter((o) => o.id !== one.id && o.parentId > 0), inside = below(all, one).filter((o) => o.id !== one.id)
  const [what, setWhat] = useState("assign")
  const [target, setTarget] = useState(0)
  const [looking, setLooking] = useState(false)
  const [done, setDone] = useState<number[]>([]) // they leave the selection with the window, which stands on it
  const several = useSeveral(), w = WORDS[what], role = roleIn(near, target)
  const can = (k: string) => { const t = WORDS[k].target; return t === "role" ? near.some((o) => o.roles.some((r) => !r.archived)) : t === "below" ? inside.length > 0 : t === "team" ? teams.length > 0 : t === "class" ? classes.length > 0 : true }
  const name = w.target === "role" ? role && titleOf(role.r) : w.target === "class" ? classes.find((c) => c.id === target)?.name : all.find((o) => o.id === target)?.name
  const does = ({ move: `Move to ${name}`, unlearn: `Take out of ${name}`, own: `Make Owner of ${one.name}`, disown: `Owner of ${one.name} no more`, remove: `Remove from ${one.name}` } as Record<string, string>)[what]
  const now = () => several.mutate({ org: what === "assign" ? role!.o.id : one.id, do: what, targetId: target, people: of.ids }, { onSuccess: (list) => { say(<Outcome list={list} did={what === "assign" ? `has ${name}` : `in ${name} now`} />); of.drop(list.filter((c) => c.done).map((c) => c.id)) } })
  return (
    <div className="mt-4 grid gap-3 border-t border-line pt-4">
      <div>
        <Label htmlFor="do" className="mb-1.5 text-small font-semibold">What to do</Label>
        <select id="do" className="input" value={what} onChange={(e) => { setWhat(e.target.value); setTarget(0); several.reset() }}>
          {Object.keys(WORDS).filter(can).map((k) => <option key={k} value={k}>{k === "remove" ? `Remove from ${one.name}` : WORDS[k].pick}</option>)}
        </select>
      </div>
      {w.target && (
        <div>
          <Label htmlFor="target" className="mb-1.5 text-small font-semibold">{w.target === "role" ? "Qualification" : w.target === "class" ? "Class" : "Team"}</Label>
          {w.target === "role" ? <RoleSelect id="target" all={near} value={target} onChange={setTarget} none="Choose one" /> : w.target === "class" ? (
            <select id="target" className="input" value={target} onChange={(e) => setTarget(Number(e.target.value))}>
              <option value={0}>Choose one</option>
              {classes.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
            </select>
          ) : <OrgSelect id="target" all={w.target === "below" ? inside : teams} value={target} onChange={setTarget} none="Choose one" />}
        </div>
      )}
      {several.isError && <Note tone="bad" role="alert">{several.error.message}</Note>}
      {w.now ? <Button type="button" disabled={!target || several.isPending} onClick={now}>{w.now} {people(of.list.length)}</Button>
        : <Button type="button" variant={what === "remove" || what === "disown" ? "danger" : "primary"} disabled={!!w.target && !target} onClick={() => setLooking(true)}>See what changes</Button>}
      {looking && (
        <Review title={does} action={({ move: "Move", unlearn: "Take out", own: "Make Owner:", disown: "Take it from", remove: "Remove" } as Record<string, string>)[what]}
          line={what === "remove" ? GONE : what === "own" ? "An Owner runs it and every team in it: people, Work Roles and Classes." : undefined}
          url={`/api/org/${one.id}/people`} req={{ do: what, targetId: target }} chosen={of.ids} refresh={ORG}
          onDone={(ids) => setDone([...done, ...ids])} onClose={() => { setLooking(false); if (done.length) of.drop(done); setDone([]) }} />
      )}
    </div>
  )
}
