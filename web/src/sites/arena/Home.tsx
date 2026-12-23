import { useQuery } from "@tanstack/react-query"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { LearnCourse, Me } from "@/api/types"
import { Button, EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { ARENA_LINE } from "@/lib/course"
import { day, inDays, isoDay } from "@/lib/format"
import { mayEnter } from "@/lib/sites"
import { CourseCard, CourseCards } from "@/shared/CourseCard"
import { CARDS } from "@/shared/Design"

const today = () => isoDay(new Date())
const PARTS = [
  { state: "open", title: "Open now", when: (c: LearnCourse) => c.closesOn && `closes ${inDays(c.closesOn, today())}` },
  { state: "scheduled", title: "Coming up", when: (c: LearnCourse) => c.opensOn && `opens ${day(c.opensOn)}` },
  { state: "finished", title: "Finished", when: (c: LearnCourse) => c.closesOn && `closed ${day(c.closesOn)}` },
]

/** The Arena: the CTFs a person may play, those open now first. */
export function Home() {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const list = useQuery({ queryKey: ["ctfs"], queryFn: () => api<LearnCourse[]>("/api/learn/courses?style=ctf") })
  const all = list.data ?? []
  const staff = mayEnter(me, "teach")
  return (
    <>
      <PageHeader title="Arena" line={ARENA_LINE} />
      {list.isError && <ReadError what="The CTFs" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="the CTFs" />}
      {list.isSuccess && all.length === 0 && (
        <EmptyState art="/art/empty-ranges.png" title="No CTFs yet"
          action={staff && <Button asChild><Link to="/teach/courses">Open Courses in Teach</Link></Button>}>
          {staff
            ? "A CTF shows up here once it is assigned to you, or Public. An Admin makes one Public in Teach."
            : "When an Instructor assigns you a CTF, or an Admin makes one Public for everyone, it shows up here."}
        </EmptyState>
      )}
      {all.length > 0 && (
        <CourseCards all={all} noun="CTFs">{(shown) => (
          <div className="grid gap-7">
            {PARTS.map((p) => ({ ...p, of: shown.filter((c) => c.state === p.state) })).filter((p) => p.of.length > 0).map((p) => (
              <section key={p.state} aria-labelledby={`ctfs-${p.state}`}>
                <h2 id={`ctfs-${p.state}`} className="section-title mb-2.5">{p.title}</h2>
                <ul className={CARDS} aria-label={p.title}>{p.of.map((c) => <CourseCard key={c.slug} c={c} staff={staff} when={p.when(c)} />)}</ul>
              </section>
            ))}
          </div>
        )}</CourseCards>
      )}
    </>
  )
}
