import { ArrowRight } from "lucide-react"
import { Link } from "react-router"
import type { Home, HomeCourse } from "@/api/types"
import { Loading, PageHeader, ReadError } from "@/components/ui"
import { windowText } from "@/lib/format"
import { campaignAt, hrefOf } from "@/lib/home"
import { pathInfo, sameSequence, studyPaths } from "@/lib/paths"
import { useKept } from "@/shared/place"
import { SearchBox } from "@/shared/SearchBox"
import { PathFacts } from "./PathFacts"
import { useLive } from "@/shared/live"

export function Paths() {
  const home = useLive<Home>(["home"], "/api/home")
  const assigned = home.data?.assigned.filter((a) => a.kind === "campaign") ?? []
  const courses = home.data?.courses ?? []
  const [filters, set] = useKept("paths", { search: "", role: "" })
  const bySlug = new Map(courses.map(c => [c.slug, c]))
  const campaigns = assigned.map(a => {
    const steps = a.steps ?? []
    const visible = steps.flatMap(s => {
      const c = s.slug && !s.locked && a.open && bySlug.get(s.slug)
      return c && (!s.version || s.version === c.version) ? [c] : []
    })
    const at = campaignAt(a)
    const next = a.open && !a.receipt && at?.status !== "passed" ? at : undefined
    return { title: a.title, href: hrefOf(a), action: "Open Campaign", kind: "Class Campaign · Required order",
      detail: a.goal, info: pathInfo(visible, steps.length), next: next?.title, dates: windowText(a) || "No dates set",
      done: a.receipt?.versions.length ?? a.stepsDone ?? 0, total: steps.length, cover: visible[0] }
  })
  const paths = studyPaths(courses).filter(p => !assigned.some(a => sameSequence(p, a.steps))).map(p => {
    const next = p.courses.find(c => c.status !== "passed")
    const done = p.courses.filter(c => c.status === "passed").length
    return { title: p.title, href: "/campaigns/explore/" + p.key, kind: "Self-paced · Suggested order",
      action: !next ? "Review path" : done || next.status === "in_progress" ? "Open path" : "Preview path",
      detail: p.courses.at(-1)?.goal, info: pathInfo(p.courses), next: next?.title, done, total: p.courses.length, cover: p.courses[0] }
  })
  const all = [...campaigns, ...paths]
  const roles = [...new Set(all.flatMap(p => p.info.roles))].sort()
  const query = filters.search.trim().toLowerCase()
  const match = (p: typeof all[number]) => (!filters.role || p.info.roles.includes(filters.role)) &&
    [p.title, p.detail, p.info.terms].join(" ").toLowerCase().includes(query)
  const groups = [
    { title: "Assigned to you", rows: campaigns.filter(match) },
    { title: "Explore paths", rows: paths.filter(match) },
  ]
  return <>
    <PageHeader title="Paths" />
    <p className="text-muted">Follow a series of Courses toward one goal.</p>
    {home.isPending ? <Loading what="your paths" /> : home.isError ?
      <ReadError what="Your paths" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} /> : <>
      {!!all.length && <div className="mt-4 flex flex-wrap gap-2">
        <SearchBox className="min-w-0 flex-1 basis-60" label="Topic or goal" value={filters.search} onChange={search => set({ ...filters, search })} />
        {(roles.length > 0 || filters.role) && <select className="input w-auto max-w-full" aria-label="Role" value={filters.role} onChange={e => set({ ...filters, role: e.target.value })}>
          <option value="">All roles</option>{roles.map(role => <option key={role}>{role}</option>)}
        </select>}
        {(query || filters.role) && <button className="chip" onClick={() => set({search: "", role: ""})}>Clear filters</button>}
      </div>}
      {groups.map(g => !!g.rows.length && <section key={g.title} className="mt-6 grid gap-3" aria-label={g.title}>
        <h2 className="section-title">{g.title}</h2>
        {g.rows.map(p => <PathCard key={p.href} {...p} />)}
      </section>)}
      {!all.length ? <p className="mt-6 text-muted">No Paths available yet. <Link className="text-accent underline" to="/courses">Browse individual Courses</Link></p> :
        !all.some(match) && <p className="mt-6 text-muted" role="status">No matching Paths.</p>}
    </>}
  </>
}

function PathCard({ title, href, kind, detail, done, total, action, cover, info, next, dates }: {
  title: string; href: string; kind: string; detail?: string; done: number; total: number; action: string; cover?: HomeCourse
  info: ReturnType<typeof pathInfo>; next?: string; dates?: string
}) {
  return <article className="panel relative grid min-w-0 overflow-hidden p-0 hover:border-accent sm:grid-cols-[22%_1fr]">
    <div className="relative hidden sm:block"><img alt="" className="pixelated absolute size-full object-cover" loading="lazy" src={cover?.banner ? `/api/courses/${cover.id}/files/banner.png` : "/art/banner-network.png"} /></div>
    <div className="min-w-0 p-4 [overflow-wrap:anywhere] sm:p-5">
      <span className="slot-label text-accent">{kind}</span>
      <h3 className="mt-1 font-display text-lead font-bold">{title}</h3>
      {detail && <p className="mt-1 text-ui text-muted">{detail}</p>}
      <div className="mt-2 grid gap-2">
        <PathFacts info={info} />
        {dates && <p className="text-small text-gold">{dates}</p>}
        {next && <p className="text-ui font-semibold">Next available · {next}</p>}
      </div>
      <div className="mt-4 flex flex-wrap items-center justify-between gap-2 text-small">
        <span>{done} of {total} Courses done</span>
        <Link to={href} aria-label={`${action}: ${title}`} className="inline-flex items-center gap-2 font-semibold text-accent after:absolute after:inset-0">
          {action}<ArrowRight className="size-4" aria-hidden />
        </Link>
      </div>
    </div>
  </article>
}
