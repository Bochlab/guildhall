import { useMutation } from "@tanstack/react-query"
import { Award, Crown, IdCard, UserMinus, X } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link, useNavigate } from "react-router"
import { api } from "@/api/client"
import type { Organization, OrgPage, OrgPerson, OrgProfile, OrgSite, Page, PersonRole, TrainerRequest } from "@/api/types"
import { More } from "@/components/more"
import { Badge, Button, EmptyState, Label, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { useAgain } from "@/shared/again"
import { useLive } from "@/shared/live"
import { HowFar } from "@/shared/Standing"
import { AddOne, GiveOne, Outcome, RoleSelect, useSaid, useSeveral } from "./change"
import { Asking, below, KIND, Level, OrgSelect, qualificationPath, ReasonWindow, Switch, teamPath, useDecide, wayPath } from "./parts"
import { OwnerReview, RemoveReview } from "./Team"

/** Somebody, for whoever runs an Organization they are in: their qualifications, teams, Classes and rights in it, all to
 * change here. tops: those of the Organizations whoever looks runs that they are in. head: their picture. */
export function Managed({ p, site, tops, own, head }: { p: OrgProfile; site: OrgSite; tops: Organization[]; own: boolean; head: ReactNode }) {
  const [id, setID] = useState(0), top = tops.find((o) => o.id === id) ?? tops[0], navigate = useNavigate()
  const all = site.organizations.filter((o) => o.owner), near = below(all, top), name = nameOf(p.email, p.name)
  const read = useLive<Page<OrgPerson>>(["org-people", "one", top.id, p.id], `/api/org/${top.id}/people/page?only=person:${p.id}`), is = read.data?.items[0]
  const page = useLive<OrgPage>(["org-page", top.id], `/api/org/${top.id}`)
  const [doing, setDoing] = useState<"give" | "own" | "disown" | "remove">(), [said, say] = useSaid(), close = () => setDoing(undefined)
  const asks = site.waiting.filter((w) => w.person.id === p.id && w.kind !== "version" && near.some((o) => o.id === w.organizationId))
  const has = is?.roles.filter((r) => r.state === "active") ?? []
  return (
    <>
      <div className="mb-5 flex flex-wrap items-start gap-4">
        {head}
        <div className="min-w-0 flex-[1_1_16rem] [&>div]:mb-0">
          <PageHeader title={name} line={<span className="flex flex-wrap items-center gap-2 [overflow-wrap:anywhere]">{p.email}{own && <Badge tone="info">You</Badge>}{is?.owner && <Badge tone="info"><Crown aria-hidden /> Owner of {top.name}</Badge>}{is?.invited && <Badge tone="dim">Invited</Badge>}{p.disabled && <Badge tone="bad">Disabled</Badge>}</span>}>
            <Switch all={tops} one={top} go={setID} />
            <Button type="button" disabled={!is} onClick={() => setDoing("give")}>Give a qualification</Button>
            {is && <More>
              <Button type="button" variant="plain" onClick={() => setDoing(is.owner ? "disown" : "own")}><Crown aria-hidden /> {is.owner ? "Owner no more" : `Make Owner of ${top.name}`}</Button>
              <Button type="button" variant="danger" onClick={() => setDoing("remove")}><UserMinus aria-hidden /> Remove from {top.name}</Button>
            </More>}
          </PageHeader>
        </div>
      </div>
      {said}
      {read.isPending && <Loading what={`what ${name} has`} />}
      {read.isError && <ReadError what={`What ${name} has`} error={read.error} onRetry={() => read.refetch()} retrying={read.isFetching} stale={!!is} className="mb-4" />}
      {read.data && !is && <EmptyState title={`${name} is not in ${top.name} now`}>Add them on People.</EmptyState>}
      {is && (
        <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,24rem)]">
          <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-6">
            {asks.length > 0 && (
              <section aria-labelledby="asks">
                <h2 id="asks" className="section-title mb-3">Waiting for an answer <span className="count">{asks.length}</span></h2>
                <ul className="rows">{asks.map((a) => <Asking key={`${a.roleId} ${a.kind}`} a={a} role />)}</ul>
              </section>
            )}
            <section aria-labelledby="has">
              <h2 id="has" className="section-title mb-3">Qualifications <span className="count">{has.length}</span></h2>
              {has.length ? <ul className="rows">{has.map((r) => <Has key={r.id} r={r} p={p} name={name} own={own} />)}</ul>
                : <p className="panel none">None yet. Give one, and {own ? "you" : "they"} can begin its training at once.</p>}
            </section>
          </div>
          <div className="grid min-w-0 gap-4 md:grid-cols-2 xl:grid-cols-1">
            <Teams p={p} is={is} top={top} near={near} say={say} />
            <Classes is={is} top={top} classes={page.data?.classes ?? []} say={say} />
            <Trains is={is} near={near} own={own} />
          </div>
        </div>
      )}
      {doing === "give" && <GiveOne person={p.id} name={own ? "yourself" : name} all={near} not={has.map((r) => r.id)} onDone={say} onClose={close} />}
      {(doing === "own" || doing === "disown") && <OwnerReview one={top} person={p.id} on={doing === "own"} onClose={close} />}
      {doing === "remove" && <RemoveReview one={top} person={p.id} onDone={() => void navigate(`/org/people?org=${top.id}`)} onClose={close} />}
    </>
  )
}

/** One qualification they have: how far they are, and the way out of it. */
function Has({ r, p, name, own }: { r: PersonRole; p: OrgProfile; name: string; own: boolean }) {
  const decide = useDecide(), [ending, setEnding] = useState(false)
  const full = p.roles.find((x) => x.id === r.id), cert = full?.kind === "certification", title = full?.name ?? r.name
  return (
    <li className="way">
      <span className="ic">{cert ? <Award aria-hidden /> : <IdCard aria-hidden />}</span>
      <div className="min-w-[min(100%,14rem)] flex-1 [overflow-wrap:anywhere]">
        <span className="flex flex-wrap items-center gap-x-2.5"><Link to={r.from ? qualificationPath(r.id) : wayPath(r.id, p.id)} className="name hover:text-accent">{title}</Link>{full?.level && <Level name={full.level} rank={full.rank} of={full.steps} />}</span>
        {full && <p className="text-small text-muted">{KIND[full.kind]} of {full.organization}</p>}
      </div>
      {full?.standing && <div className="flex-[0_1_16rem]"><HowFar s={full.standing} of={`${name}, ${r.name}`} /></div>}
      {!r.from && <span className="acts">
        <Button asChild variant="normal" size="sm"><Link to={wayPath(r.id, p.id)}>Open<span className="sr-only"> {r.name}</span></Link></Button>
        <Button type="button" variant="danger" size="sm" onClick={() => { decide.reset(); setEnding(true) }}>End<span className="sr-only"> {r.name}</span></Button>
      </span>}
      {ending && (
        <ReasonWindow title={`End ${r.name} for ${own ? "yourself" : name}?`} line="They no longer have it. The record of it stays, and they can ask again." action="End" busy={decide.isPending} error={decide.error}
          onGo={(reason) => decide.mutate({ role: r.id, person: p.id, decision: "end", reason, revision: r.revision }, { onSuccess: () => setEnding(false) })} onCancel={() => setEnding(false)} />
      )}
    </li>
  )
}

/** One line of a panel: what they are in, and the way out of it. */
const In = ({ out, says, busy, children }: { out: () => void; says: string; busy: boolean; children: ReactNode }) => (
  <li className="flex items-center gap-2 border-b border-line pb-1.5 last:border-0 last:pb-0">
    <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{children}</span>
    <Button type="button" variant="danger" size="icon-sm" disabled={busy} onClick={out}><X aria-hidden /><span className="sr-only">{says}</span></Button>
  </li>
)

function Teams({ p, is, top, near, say }: { p: OrgProfile; is: OrgPerson; top: Organization; near: Organization[]; say: (said: ReactNode) => void }) {
  const [to, setTo] = useState(0), several = useSeveral()
  const free = near.filter((o) => o.id !== top.id && !is.teams.some((t) => t.id === o.id)), name = (id: number) => near.find((o) => o.id === id)?.name ?? "it"
  const go = (what: "add" | "remove", id: number) => several.mutate({ org: id, do: what, people: [is.id] }, { onSuccess: (list) => { setTo(0); say(<Outcome list={list} did={what === "add" ? `in ${name(id)} now` : `out of ${name(id)}, and still in ${top.name}`} />) } })
  return (
    <section className="panel" aria-labelledby="teams">
      <h2 id="teams" className="section-title">Teams <span className="count">{is.teams.length}</span></h2>
      {is.teams.length ? <ul className="grid gap-1.5">{is.teams.map((t) => <In key={t.id} busy={several.isPending} says={`Take out of ${t.name}`} out={() => go("remove", t.id)}><Link to={teamPath(t.id)} className="font-semibold hover:text-accent">{t.name}</Link>{p.places.some((x) => x.id === t.id && x.owner) && <span className="ml-2"><Badge tone="info"><Crown aria-hidden /> Owner</Badge></span>}</In>)}</ul>
        : <p className="text-small text-muted">In no team, only in {top.name}.</p>}
      {free.length > 0 && <AddOne action="Add" value={to} busy={several.isPending} onAdd={() => go("add", to)}><Label htmlFor="to-team" className="mb-1.5 text-small font-semibold">Add to a team</Label><OrgSelect id="to-team" all={free} value={to} onChange={setTo} none="Choose one" /></AddOne>}
      {several.isError && <Note tone="bad" role="alert" className="mt-3">{several.error.message}</Note>}
    </section>
  )
}

function Classes({ is, top, classes, say }: { is: OrgPerson; top: Organization; classes: OrgPage["classes"]; say: (said: ReactNode) => void }) {
  const [to, setTo] = useState(0), several = useSeveral(), free = classes.filter((c) => !is.classes.some((x) => x.id === c.id))
  if (!classes.length && !is.classes.length) return null
  const go = (what: "learn" | "unlearn", id: number, name = "it") => several.mutate({ org: top.id, do: what, targetId: id, people: [is.id] }, { onSuccess: (list) => { setTo(0); say(<Outcome list={list} did={what === "learn" ? `in ${name} now, with what is assigned to it` : `out of ${name}`} />) } })
  return (
    <section className="panel" aria-labelledby="classes">
      <h2 id="classes" className="section-title">Classes <span className="count">{is.classes.length}</span></h2>
      {is.classes.length ? <ul className="grid gap-1.5">{is.classes.map((c) => <In key={c.id} busy={several.isPending} says={`Take out of ${c.name}`} out={() => go("unlearn", c.id, c.name)}><b>{c.name}</b></In>)}</ul> : <p className="text-small text-muted">Learns in no Class of {top.name}.</p>}
      {free.length > 0 && <AddOne action="Add" value={to} busy={several.isPending} onAdd={() => go("learn", to, free.find((c) => c.id === to)?.name)}>
        <Label htmlFor="to-class" className="mb-1.5 text-small font-semibold">Add to a Class</Label>
        <select id="to-class" className="input" value={to} onChange={(e) => setTo(Number(e.target.value))}><option value={0}>Choose one</option>{free.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select>
      </AddOne>}
      {several.isError && <Note tone="bad" role="alert" className="mt-3">{several.error.message}</Note>}
    </section>
  )
}

/** The qualifications they are a trainer of. */
function Trains({ is, near, own }: { is: OrgPerson; near: Organization[]; own: boolean }) {
  const [role, setRole] = useState(0), again = useAgain()
  const set = useMutation({ mutationFn: ({ role, ...req }: TrainerRequest & { role: number }) => api(`/api/work-roles/${role}/trainers`, req satisfies TrainerRequest), onSuccess: () => setRole(0), onSettled: again })
  return (
    <section className="panel" aria-labelledby="trains">
      <h2 id="trains" className="section-title">Trainer of <span className="count">{is.trains.length}</span></h2>
      <p className="mb-3 text-small text-muted">A trainer answers who asks for it, and signs Skillbooks{own && ", never their own"}.</p>
      {is.trains.length > 0 && <ul className="grid gap-1.5">{is.trains.map((r) => <In key={r.id} busy={set.isPending} says={`Trainer of ${r.name} no more`} out={() => set.mutate({ role: r.id, personId: is.id, trains: false })}><Link to={qualificationPath(r.id)} className="font-semibold hover:text-accent">{r.name}</Link></In>)}</ul>}
      {near.some((o) => o.roles.length > 0) && <AddOne action="Make trainer" value={role} busy={set.isPending} onAdd={() => set.mutate({ role, personId: is.id, trains: true })}><Label htmlFor="to-train" className="mb-1.5 text-small font-semibold">Qualification</Label><RoleSelect id="to-train" all={near} value={role} onChange={setRole} none="Choose one" not={is.trains.map((r) => r.id)} /></AddOne>}
      {set.isError && <Note tone="bad" role="alert" className="mt-3">{set.error.message}</Note>}
    </section>
  )
}
