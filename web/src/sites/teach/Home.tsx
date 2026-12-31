import { SimulationOverview } from "./SimulationList"
import { ArrowRight } from "lucide-react"
import { Link } from "react-router"
import type { TeachHome, TeachItem } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Loading, nameOf, PageHeader, ReadError } from "@/components/ui"
import { inDays, kindOf, minute, windowText } from "@/lib/format"
import { useLive } from "@/shared/live"

/** Teach: the Exams that wait for a sign-off, who is past due, and what is open now or soon. */
export function Home() {
  const home = useLive<TeachHome>(["teach"], "/api/teach")
  const h = home.data
  const today = h?.today ?? ""
  const nothing = !!h && !(h.reviewsAll || h.runningAll || h.lateAll || h.newerAll)
  const more = (n: number, shown: number, to: string, what: string) => n > shown && <Link to={to} className="mt-2 inline-block text-small font-semibold text-accent hover:underline">All {n} {what}</Link>
  return (
    <>
      <PageHeader title="Teach" line="Assign published Courses and Ranges to people or Classes. Learners find them in Learn and play CTFs in Arena.">
        <Button asChild variant="normal"><Link to="/teach/active">In progress</Link></Button>
        <Button asChild><Link to="/teach/assignments/new">New Assignment</Link></Button>
      </PageHeader>
      <SimulationOverview />
      {home.isError && <ReadError what="What waits for you" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} stale={!!h} className="mb-4" />}
      {home.isPending && <Loading what="what waits for you" />}
      {nothing && <EmptyState art="/art/empty-deps.png" title="No Exams to sign off or deadlines to track">Choose New Assignment to share a published Course or Range. For Campaign portfolios, open <Link className="text-accent underline" to="/teach/classes">Classes</Link> and select a Campaign under Progress.</EmptyState>}
      {h && !nothing && (
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.45fr)]">
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
          <section aria-labelledby="todo-title">
            <h2 id="todo-title" className="section-title mb-2.5">Exams to sign off</h2>
            {h.reviewsAll === 0 ? <EmptyState small title="No Exam waits for you" /> : <ul className="rows">
              {h.reviews.map((r) => (
                <li key={`${r.assignmentId}-${r.personId}`}>
                  <Link to={`/teach/reviews/${r.assignmentId}/${r.personId}`} className="way">
                    <Avatar email={r.email} avatar={r.avatar} size={30} />
                    <span className="min-w-[min(100%,12rem)] flex-1">
                      <b className="block [overflow-wrap:anywhere]">{r.title}</b>
                      <span className="text-small text-muted">{nameOf(r.email)} · waits since {minute(r.readyAt)}</span>
                    </span>
                    <ArrowRight className="size-4 text-muted max-sm:hidden" aria-hidden />
                  </Link>
                </li>
              ))}
            </ul>}
            {more(h.reviewsAll, h.reviews.length, "/teach/reviews", "Exams to sign off")}
          </section>
          <section aria-labelledby="running-title">
            <h2 id="running-title" className="section-title mb-2.5">Assignments with opening or closing dates</h2>
            {h.runningAll === 0 ? (
              <EmptyState small title="None is open or about to open">One without such dates is always open, and shows under all Assignments.</EmptyState>
            ) : <ul className="rows">
              {h.running.map((a) => {
                const opens = a.opensOn > today
                return (
                  <li key={a.id}>
                    <Link to={`/teach/assignments/${a.id}`} className="way">
                      <span className="min-w-[min(100%,12rem)] flex-1">
                        <b className="block [overflow-wrap:anywhere]">{a.title}</b>
                        <span className="text-small text-muted">{kindOf(a)} · {a.to} · {windowText(a)}</span>
                      </span>
                      <span className="acts">
                        <span className="text-small text-muted">{a.kind === "campaign" ? `${a.people} in it` : `${a.done}/${a.people} ${a.kind === "blueprint" ? "launched" : "passed"}`}</span>
                        <Badge tone={opens ? "dim" : "warn"}>{opens ? `opens ${inDays(a.opensOn, today)}` : a.closesOn ? `open, closes ${inDays(a.closesOn, today)}` : "open"}</Badge>
                      </span>
                      <ArrowRight className="size-4 text-muted max-sm:hidden" aria-hidden />
                    </Link>
                  </li>
                )
              })}
            </ul>}
            <p className="mt-2 text-small text-muted">{h.runningAll > h.running.length && `and ${h.runningAll - h.running.length} more, under `}<Link to="/teach/assignments" className="font-semibold text-accent hover:underline">All Assignments</Link></p>
          </section>
        </div>
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
          <Few title="Past due" none="Nobody is past due." list={h.late} all={h.lateAll} note={(a) => `${a.pastDue} ${a.pastDue === 1 ? "person" : "people"}`} />
          <Few title="Release updates" none="Every Assignment gives the newest release." list={h.newerRelease} all={h.newerAll} note={(a) => `gives ${a.version}, ${a.newer} is out`} />
        </div>
      </div>
      )}
    </>
  )
}

/** A short list of Assignments that need a look, and why. */
function Few({ title, none, list, all, note }: { title: string; none: string; list: TeachItem[]; all: number; note: (a: TeachItem) => string }) {
  return (
    <section className="panel" aria-label={title}>
      <h2 className="section-title mb-2">{title}</h2>
      {all === 0 && <p className="text-small text-muted">{none}</p>}
      <ul className="chk">
        {list.map((a) => (
          <li key={a.id}><Link to={`/teach/assignments/${a.id}`} className="min-w-0 [overflow-wrap:anywhere] hover:underline">{a.title}</Link><span className="v">{note(a)}</span></li>
        ))}
      </ul>
      {all > list.length && <p className="mt-2 text-small text-muted">and {all - list.length} more, under <Link to="/teach/assignments" className="text-accent hover:underline">Assignments</Link></p>}
    </section>
  )
}
