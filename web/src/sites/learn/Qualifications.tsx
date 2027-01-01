import { Award, IdCard } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import type { LearnRole, LearnRoles } from "@/api/types"
import { Badge, Button, EmptyState, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { plural } from "@/lib/course"
import { byNeed, titleOf, todo } from "@/lib/roles"
import { QualificationArt, SMALL_CARDS } from "@/shared/Art"
import { FilterLine, found } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { useKept } from "@/shared/place"
import { Event } from "@/shared/RoleEvent"
import { HowFar } from "@/shared/Standing"
import { AskWindow, useStep } from "@/shared/asking"

/** What the person qualifies in, in their Organizations: the ones they have, those they asked for and every other they can ask for. */
export function Qualifications() {
  const list = useLive<LearnRoles>(["learn-roles"], "/api/learn/roles")
  const of = (is: (x: LearnRole) => boolean) => list.data?.roles.filter(is) ?? []
  const asked = of((x) => x.state === "requested"), open = of((x) => x.open)
  const parts = [
    { id: "yours", title: "Yours", none: "You have no qualification yet.", roles: byNeed(of((x) => x.state === "active")) },
    { id: "asked", title: "Waiting for an answer", roles: asked },
  ]
  const before = of((x) => !x.open && x.state !== "active" && x.state !== "requested")
  return (
    <>
      <PageHeader title="Qualifications" line="A Work Role is a job you train for in your Organization, and a certification comes on top of one. Open one to see what it asks of you." />
      {list.isError && <ReadError what="Your qualifications" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="your qualifications" />}
      {list.data && (!list.data.organizations.length && !list.data.roles.length
        ? <EmptyState title="You are in no Organization">An Owner of one can invite you. Its qualifications are then here to ask for.</EmptyState>
        : <div className="grid gap-6">
          {parts.map((part) => <Part key={part.id} {...part} />)}
          <Open roles={open} none={asked.length || list.data.roles.length ? "There are no others." : "Your Organization has none yet."} />
          <Part id="before" title="Before" roles={before} />
        </div>)}
    </>
  )
}

function Part({ id, title, none, roles }: { id: string; title: string; none?: string; roles: LearnRole[] }) {
  if (!roles.length && !none) return null
  return (
    <section aria-labelledby={id}>
      <h2 id={id} className="section-title mb-3">{title}{roles.length > 0 && <span className="count">{roles.length}</span>}</h2>
      {roles.length ? <ul className="rows">{roles.map((x) => <Row key={x.id} x={x} />)}</ul> : <p className="panel none">{none}</p>}
    </section>
  )
}

/** Every qualification of the Organization that they can ask for, each once with its levels: those of their own teams first. */
function Open({ roles, none }: { roles: LearnRole[]; none: string }) {
  const [search, setSearch] = useKept("open search", ""), [category, setCategory] = useKept("open category", "")
  const under = (x: LearnRole) => x.category || (x.kind === "certification" ? "Certifications" : x.team)
  const by = new Map<string, LearnRole[]>()
  for (const x of [...roles].sort((a, b) => Number(b.yours) - Number(a.yours))) { const k = `${x.organization}\n${x.name}`; by.set(k, [...by.get(k) ?? [], x]) }
  const cards = [...by.values()], all = [...new Set(cards.map(([x]) => under(x)))].sort((a, b) => a.localeCompare(b))
  const shown = cards.filter(([x]) => (!category || under(x) === category) && found(search, [x.name, x.description, x.organization, under(x)]))
  return (
    <section aria-labelledby="open">
      <h2 id="open" className="section-title mb-1">You can ask for{cards.length > 0 && <span className="count">{cards.length}</span>}</h2>
      {cards.length > 0 && <p className="mb-3 text-small text-muted">Everything your Organization trains people for. An Owner or a trainer of it answers.</p>}
      {!cards.length ? <p className="panel none">{none}</p> : <>
        <FilterLine what="qualifications" total={cards.length} shown={shown.length} value={search} onChange={setSearch}>
          {all.length > 1 && <select aria-label="Category" className="input w-auto max-w-full" value={category} onChange={(e) => setCategory(e.target.value)}><option value="">Every category</option>{all.map((c) => <option key={c}>{c}</option>)}</select>}
        </FilterLine>
        {shown.length ? <ul className={SMALL_CARDS}>{shown.map((levels) => <OpenCard key={levels[0].id} levels={levels} under={under(levels[0])} />)}</ul>
          : <EmptyState small title="No qualifications match this filter" action={<Button type="button" variant="normal" size="sm" onClick={() => { setSearch(""); setCategory("") }}>Clear filter</Button>} />}
      </>}
    </section>
  )
}

/** One they can ask for, at each of its levels: what it is for, and how much it asks. */
function OpenCard({ levels, under }: { levels: LearnRole[]; under: string }) {
  const [asking, setAsking] = useState<LearnRole>(), [x] = levels, cert = x.kind === "certification", Icon = cert ? Award : IdCard
  const asks = (x: LearnRole) => [x.steps && plural(x.steps, "training step"), x.book && "Skillbook"].filter(Boolean).join(" · ")
  return (
    <li className="flex">
      <article className="bp">
        <QualificationArt q={x} under={under} />
        <div className="flex flex-1 flex-col gap-2 p-3 [overflow-wrap:anywhere]">
          <h3 className="name"><Link to={`/qualifications/${x.id}`} className="opens">{x.name}</Link></h3>
          <p className="-mt-1.5 flex items-center gap-1.5 text-count text-muted"><Icon aria-hidden className={`size-3.5 flex-none ${cert ? "text-gold" : ""}`} /><span className="min-w-0 truncate" title={x.organization}>{cert ? "Certification" : "Work Role"} of {x.team}</span></p>
          {x.description && <p className="line-clamp-2 text-small text-muted" title={x.description}>{x.description}</p>}
          <ul className="mt-auto grid gap-2 pt-1">
            {levels.map((l) => (
              <li key={l.id} className="flex items-center gap-2">
                <span className="min-w-0 flex-1 text-small">{l.level && <Link to={`/qualifications/${l.id}`} className="relative z-1 block font-semibold text-violet hover:text-accent">{l.level}</Link>}<span className="block text-count text-muted">{asks(l)}</span></span>
                <Button type="button" variant="add" size="sm" className="relative z-1" aria-label={`Ask for it: ${titleOf(l)}`} onClick={() => setAsking(l)}>Ask for it</Button>
              </li>
            ))}
          </ul>
        </div>
      </article>
      {asking && <AskWindow x={asking} step="ask" onClose={() => setAsking(undefined)} />}
    </li>
  )
}

function Row({ x }: { x: LearnRole }) {
  const back = useStep(x, "withdraw"), name = titleOf(x), now = todo(x)
  return (
    <li className={`way relative ${now ? "main" : ""}`}>
      <span className="ic">{x.kind === "certification" ? <Award aria-hidden /> : <IdCard aria-hidden />}</span>
      <div className="min-w-[min(100%,14rem)] flex-1 [overflow-wrap:anywhere]">
        <Link to={`/qualifications/${x.id}`} className="name hover:text-accent">{x.name}</Link>{x.level && <span className="ml-2 align-[2px]"><Badge tone="info">{x.level}</Badge></span>}{x.archived && <span className="ml-2 align-[2px]"><Badge tone="dim">Archived</Badge></span>}
        <p className="text-small text-muted">{x.kind === "certification" ? "Certification" : "Work Role"} of {x.organization}</p>
        {now ? <p className="mt-1 font-semibold text-gold">{now}</p> : x.description && <p className="mt-1 line-clamp-2 text-small">{x.description}</p>}
      </div>
      {x.standing ? <div className="flex-[0_1_18rem]"><HowFar s={x.standing} returned={x.returned} of={name} /></div>
        : x.last && <div className="flex-[0_1_18rem] text-small"><Event e={x.last} /></div>}
      {x.state === "requested" && <Button type="button" variant="normal" size="sm" aria-label={`Take it back: ${name}`} disabled={back.isPending} onClick={() => back.mutate({})}>Take it back</Button>}
      {back.isError && <Note tone="bad" role="alert" className="w-full">{back.error.message}</Note>}
    </li>
  )
}
