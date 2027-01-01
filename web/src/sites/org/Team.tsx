import { Archive, Award, Crown, IdCard, Pencil, Plus, UserMinus, UserPlus } from "lucide-react"
import { useState } from "react"
import { Link, useNavigate, useParams } from "react-router"
import type { Organization, OrgPerson } from "@/api/types"
import { Badge, Button, EmptyState, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { people } from "@/lib/course"
import { titleOf } from "@/lib/roles"
import { ORG } from "@/shared/again"
import { Cell, Listing, NoCell, paged, Table } from "@/shared/Listing"
import { usePage } from "@/shared/page"
import { Review } from "@/shared/Review"
import { useTrail } from "@/shared/trail"
import { AddPeople, GiveWindow, Outcome, useSaid, useSeveral } from "./change"
import { below, Person, qualificationPath, teamPath, topOf, useOrg } from "./parts"
import { Retire, TeamForm } from "./Teams"

/** One team, or the Organization itself: who is in it, what it qualifies people for and the teams in it, all to change here. */
export function Team() {
  const id = Number(useParams().id), site = useOrg(), all = site.data?.organizations.filter((o) => o.owner) ?? [], one = all.find((o) => o.id === id)
  useTrail(one?.name)
  return (
    <>
      {site.isError && <ReadError what="The team" error={site.error} onRetry={() => site.refetch()} retrying={site.isFetching} stale={!!site.data} className="mb-4" />}
      {site.isPending && <Loading what="the team" />}
      {site.data && (one ? <Inside key={one.id} one={one} all={all} /> : <><h1 className="mb-4.5">Team</h1><EmptyState title="This team is not yours to change" action={<Button asChild variant="normal"><Link to="/org/teams">Teams</Link></Button>}>You do not run it, it is retired, or there is no such team.</EmptyState></>)}
    </>
  )
}

type Doing = "add" | "edit" | "make" | "retire" | { give: number; name: string } | { own: OrgPerson; on: boolean } | { remove: OrgPerson }

function Inside({ one, all }: { one: Organization; all: Organization[] }) {
  const navigate = useNavigate(), top = topOf(all, one), team = one.within.length > 0
  const [doing, setDoing] = useState<Doing>(), [said, say] = useSaid(), several = useSeveral()
  const l = usePage<OrgPerson>("org-people", `/api/org/${one.id}/people/page`, {})
  const close = () => setDoing(undefined), inside = below(all, one).filter((o) => o.parentId === one.id), roles = one.roles.filter((r) => !r.archived)
  const out = (p: OrgPerson) => (team ? several.mutate({ org: one.id, do: "remove", people: [p.id] }, { onSuccess: (list) => say(<Outcome list={list} did={`out of ${one.name}, and still in ${top.name}`} />) }) : setDoing({ remove: p }))
  return (
    <>
      <PageHeader title={one.name} line={<>{one.description && <span className="block">{one.description}</span>}<span className="block text-small">{team ? `Team in ${one.within.join(" / ")}` : "Organization"}. {people(one.people)}.</span></>}>
        <Button type="button" onClick={() => setDoing("add")}><UserPlus aria-hidden /> Add people</Button>
        {one.edits && <Button type="button" variant="edit" onClick={() => setDoing("edit")}><Pencil aria-hidden /> Edit</Button>}
        {one.edits && team && <Button type="button" variant="danger" onClick={() => setDoing("retire")}><Archive aria-hidden /> Retire</Button>}
      </PageHeader>
      {said}
      {several.isError && <Note tone="bad" role="alert" className="mb-5">{several.error.message}</Note>}
      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,24rem)]">
        <section className="min-w-0" aria-labelledby="in-it">
          <h2 id="in-it" className="section-title mb-3">Who is in it</h2>
          <Listing what="people" {...paged(l)} empty={<EmptyState title={`Nobody is in ${one.name} yet`} action={<Button type="button" variant="add" onClick={() => setDoing("add")}>Add people</Button>}>Add somebody who has an account, or invite new people by a link.</EmptyState>}>
            <Table label="People" head={["Person", inside.length > 0 && "Teams in it", "Qualifications", null].filter((h) => h !== false)}>
              {l.data?.items.map((p) => (
                <tr key={p.id} className="relative">
                  <td className="sm:min-w-56"><Person p={p} opens />{(p.owner || p.disabled || p.invited || !p.member) && <span className="mt-1.5 flex flex-wrap gap-1.5">{p.owner && <Badge tone="info"><Crown aria-hidden /> Owner</Badge>}{p.disabled ? <Badge tone="bad">Disabled</Badge> : p.invited ? <Badge tone="dim">Invited</Badge> : !p.member && <Badge tone="dim">Only learns here</Badge>}</span>}</td>
                  {inside.length > 0 && (p.teams.length ? <Cell label="Teams in it">{p.teams.map((t) => t.name).join(", ")}</Cell> : <NoCell />)}
                  {p.roles.some((r) => r.state === "active") ? <Cell label="Qualifications">{p.roles.filter((r) => r.state === "active").map((r) => <span key={r.id} className="block">{r.name}</span>)}</Cell> : <NoCell />}
                  <td>{p.member && (
                    <span className="flex flex-wrap justify-end gap-1.5 max-sm:justify-start">
                      <Button type="button" variant="normal" size="sm" onClick={() => setDoing({ own: p, on: !p.owner })}>{p.owner ? "Owner no more" : "Make Owner"}<span className="sr-only">: {nameOf(p.email, p.name)}</span></Button>
                      <Button type="button" variant="danger" size="sm" disabled={several.isPending} onClick={() => out(p)}><UserMinus aria-hidden /> Take out<span className="sr-only"> {nameOf(p.email, p.name)}</span></Button>
                    </span>
                  )}</td>
                </tr>
              ))}
            </Table>
          </Listing>
        </section>
        <div className="grid min-w-0 gap-4 md:grid-cols-2 xl:grid-cols-1">
          <section className="panel" aria-labelledby="its-roles">
            <h2 id="its-roles" className="section-title">Its qualifications <span className="count">{roles.length}</span></h2>
            {roles.length ? <ul className="grid gap-2">{roles.map((r) => (
              <li key={r.id} className="flex items-center gap-2.5 border-b border-line pb-2 last:border-0 last:pb-0">
                {r.kind === "certification" ? <Award className="size-4 flex-none text-gold" aria-hidden /> : <IdCard className="size-4 flex-none text-muted" aria-hidden />}
                <span className="min-w-0 flex-1 [overflow-wrap:anywhere]"><Link to={qualificationPath(r.id)} className="font-semibold hover:text-accent">{titleOf(r)}</Link><span className="block text-small text-muted">{people(r.people)}{r.asking > 0 && <span className="text-gold">, {r.asking} asking</span>}</span></span>
                <Button type="button" variant="add" size="sm" onClick={() => setDoing({ give: r.id, name: titleOf(r) })}>Give<span className="sr-only"> {titleOf(r)} to people</span></Button>
              </li>
            ))}</ul> : <p className="text-small text-muted">None of its own. Everybody in {top.within[0] ?? top.name} can have those of every team.</p>}
          </section>
          <section className="panel" aria-labelledby="teams-in-it">
            <h2 id="teams-in-it" className="section-title">Teams in it <span className="count">{inside.length}</span></h2>
            {inside.length > 0 && <ul className="grid gap-2">{inside.map((o) => <li key={o.id} className="flex items-baseline gap-2 [overflow-wrap:anywhere]"><Link to={teamPath(o.id)} className="min-w-0 flex-1 font-semibold hover:text-accent">{o.name}</Link><span className="text-small text-muted">{people(o.people)}</span></li>)}</ul>}
            <Button type="button" variant="add" size="sm" className={inside.length ? "mt-3.5" : ""} onClick={() => setDoing("make")}><Plus aria-hidden /> New team</Button>
          </section>
        </div>
      </div>
      {doing === "add" && <AddPeople all={all} into={one} onDone={say} onClose={close} />}
      {doing === "edit" && <TeamForm all={all} team={one} onClose={close} />}
      {doing === "make" && <TeamForm all={all} parent={one} onClose={close} onMade={(id) => void navigate(teamPath(id))} />}
      {doing === "retire" && <Retire team={one} inside={below(all, one).length - 1} onClose={close} onDone={() => void navigate("/org/teams")} />}
      {typeof doing === "object" && "give" in doing && <GiveWindow role={doing.give} name={doing.name} org={one.id} onDone={say} onClose={close} />}
      {typeof doing === "object" && "own" in doing && <OwnerReview one={one} person={doing.own.id} on={doing.on} onClose={close} />}
      {typeof doing === "object" && "remove" in doing && <RemoveReview one={one} person={doing.remove.id} onClose={close} />}
    </>
  )
}

/** Names somebody an Owner of it, or takes that away, after a look. */
export const OwnerReview = ({ one, person, on, onClose }: { one: Organization; person: number; on: boolean; onClose: () => void }) => (
  <Review title={on ? `Make Owner of ${one.name}` : `Owner of ${one.name} no more`} action={on ? "Make Owner:" : "Take it from"} line={on ? "An Owner runs it and every team in it: people, Work Roles and Classes." : undefined}
    url={`/api/org/${one.id}/people`} req={{ do: on ? "own" : "disown", targetId: 0 }} chosen={[person]} refresh={ORG} onClose={onClose} />
)
/** Takes somebody out of an Organization, after a look at what ends. */
export const RemoveReview = ({ one, person, onDone, onClose }: { one: Organization; person: number; onDone?: () => void; onClose: () => void }) => (
  <Review title={`Remove from ${one.name}`} action="Remove" line={GONE} url={`/api/org/${one.id}/people`} req={{ do: "remove", targetId: 0 }} chosen={[person]} refresh={ORG} onDone={(ids) => { if (ids.length) onDone?.() }} onClose={onClose} />
)
export const GONE = "Their Classes, seats, grades and what they have in other Organizations stay. Their qualifications here end, and the record stays."
