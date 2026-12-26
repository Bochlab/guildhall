import { ArrowRight } from "lucide-react"
import { Link } from "react-router"
import type { Home, HomeCourse } from "@/api/types"
import { Loading, PageHeader, ReadError } from "@/components/ui"
import { plural } from "@/lib/course"
import { campaignAt, hrefOf } from "@/lib/home"
import { studyPaths } from "@/lib/paths"
import { useLive } from "@/shared/live"

export function Paths() {
  const home = useLive<Home>(["home"], "/api/home")
  const assigned = home.data?.assigned.filter((a) => a.kind === "campaign") ?? []
  const courses = home.data?.courses ?? []
  // An assigned copy already has a destination with the right dates and portfolio.
  const paths = studyPaths(courses).filter((p) => !assigned.some((a) =>
    a.title === p.title && a.steps?.length === p.courses.length && a.steps.every((s, i) => s.slug === p.courses[i].slug)))
  return <>
    <PageHeader title="Paths" />
    <p className="text-muted">Follow a series of Courses toward one goal.</p>
    {home.isPending ? <Loading what="your paths" /> : home.isError ?
      <ReadError what="Your paths" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} /> : <>
      {assigned.length > 0 && <section className="mt-6 grid gap-3" aria-labelledby="assigned-paths">
        <h2 className="section-title" id="assigned-paths">Assigned to you</h2>
        {assigned.map((a) => <PathCard key={a.id} title={a.title} href={hrefOf(a)} action="Open Campaign" kind="Class Campaign"
          detail={a.goal || campaignAt(a)?.title} done={a.receipt?.versions.length ?? a.stepsDone ?? 0} total={a.steps?.length ?? 0} cover={courses.find((c) => c.slug === campaignAt(a)?.slug)} />)}
      </section>}
      <section className="mt-6 grid gap-3" aria-labelledby="explore">
        <h2 className="section-title" id="explore">Explore paths</h2>
        {paths.map(({ title, courses, key }) => {
          const next = courses.find((c) => c.status !== "passed")
          const done = courses.filter((c) => c.status === "passed").length
          return <PathCard key={key} title={title} href={`/campaigns/explore/${key}`} kind="Self-paced"
            action={!next ? "Review path" : done || next.status === "in_progress" ? "Open path" : "Preview path"}
            detail={next ? `${done ? "Up next" : "First Course"} · ${next.title}` : "All Courses passed"}
            done={done} total={courses.length} cover={courses[0]} />
        })}
        {!paths.length && <p className="text-muted">No self-paced paths are available yet. <Link className="text-accent underline" to="/courses">Browse individual Courses</Link></p>}
      </section>
    </>}
  </>
}

function PathCard({ title, href, kind, detail, done, total, action, cover }: {
  title: string; href: string; kind: string; detail?: string; done: number; total: number; action: string; cover?: HomeCourse
}) {
  return <article className="panel relative grid min-w-0 overflow-hidden p-0 hover:border-accent sm:grid-cols-[22%_1fr]">
    <div className="relative hidden sm:block"><img alt="" className="pixelated absolute size-full object-cover" loading="lazy" src={cover?.banner ? `/api/courses/${cover.id}/files/banner.png` : "/art/banner-network.png"} /></div>
    <div className="min-w-0 p-4 [overflow-wrap:anywhere] sm:p-5">
      <span className="slot-label text-accent">{kind}</span>
      <h3 className="mt-1 font-display text-lead font-bold">{title}</h3>
      {detail && <p className="mt-1 text-ui text-muted">{detail}</p>}
      <div className="mt-4 flex flex-wrap items-center justify-between gap-2 text-small">
        <span>{done > 0 ? `${done} of ${total} Courses done` : plural(total, "Course")}</span>
        <Link to={href} aria-label={`${action}: ${title}`} className="inline-flex items-center gap-2 font-semibold text-accent after:absolute after:inset-0">
          {action}<ArrowRight className="size-4" aria-hidden />
        </Link>
      </div>
    </div>
  </article>
}
