import { Award, IdCard } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import type { LearnRole, LearnRoles } from "@/api/types"
import { Badge, Button, EmptyState, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { titleOf, todo } from "@/lib/roles"
import { useLive } from "@/shared/live"
import { Event } from "@/shared/RoleEvent"
import { HowFar } from "@/shared/Standing"
import { AskWindow, useStep } from "./asking"

/** What the person qualifies in, in their Organizations: the ones they have, those they asked for and those they can. */
export function Qualifications() {
  const list = useLive<LearnRoles>(["learn-roles"], "/api/learn/roles")
  const of = (is: (x: LearnRole) => boolean) => list.data?.roles.filter(is) ?? []
  const asked = of((x) => x.state === "requested"), open = of((x) => x.open)
  const parts = [
    { id: "yours", title: "Yours", none: "You have no qualification yet.", roles: of((x) => x.state === "active").sort((a, b) => Number(!!todo(b)) - Number(!!todo(a))) },
    { id: "asked", title: "Waiting for an answer", roles: asked },
    { id: "open", title: "You can ask for", none: asked.length ? "There are no others." : "Your Organizations have no other now.", roles: open },
    { id: "before", title: "Before", roles: of((x) => !x.open && x.state !== "active" && x.state !== "requested") },
  ]
  return (
    <>
      <PageHeader title="Qualifications" line="A Work Role is a job you train for in your Organization, and a certification comes on top of one. Open one to see what it asks of you." />
      {list.isError && <ReadError what="Your qualifications" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="your qualifications" />}
      {list.data && (!list.data.organizations.length && !list.data.roles.length
        ? <EmptyState title="You are in no Organization">An Owner of one can invite you. Its qualifications are then here to ask for.</EmptyState>
        : <div className="grid gap-6">
          {parts.map(({ id, title, none, roles }) => (roles.length > 0 || none) && (
            <section key={id} aria-labelledby={id}>
              <h2 id={id} className="section-title mb-3">{title}{roles.length > 0 && <span className="count">{roles.length}</span>}</h2>
              {roles.length ? <ul className="rows">{roles.map((x) => <Row key={x.id} x={x} />)}</ul> : <p className="panel none">{none}</p>}
            </section>
          ))}
        </div>)}
    </>
  )
}

function Row({ x }: { x: LearnRole }) {
  const [asking, setAsking] = useState(false)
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
        : x.last && <div className="flex-[0_1_18rem] text-small"><Event e={x.last} alone /></div>}
      {x.state === "requested" && <Button type="button" variant="normal" size="sm" aria-label={`Take it back: ${name}`} disabled={back.isPending} onClick={() => back.mutate({})}>Take it back</Button>}
      {x.open && <Button type="button" variant="normal" size="sm" aria-label={`Ask for it: ${name}`} onClick={() => setAsking(true)}>Ask for it</Button>}
      {back.isError && <Note tone="bad" role="alert" className="w-full">{back.error.message}</Note>}
      {asking && <AskWindow x={x} step="ask" onClose={() => setAsking(false)} />}
    </li>
  )
}
