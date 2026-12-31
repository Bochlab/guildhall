import { Award, Bookmark, CalendarDays, GraduationCap, type LucideIcon } from "lucide-react"
import { useEffect, type ReactNode } from "react"
import { useMe } from "@/shared/me"
import { useReturningToRow } from "@/shared/place"
import { LevelMeter } from "./Home"
import "./portfolio.css"
import { Link, useLocation } from "react-router"
import type { Home } from "@/api/types"
import { Avatar, EmptyState, Loading, nameOf, PageHeader, ReadError } from "@/components/ui"
import { assignmentDates, byCourse } from "@/lib/home"
import { HomeCalendar } from "./HomeCalendar"
import { Results } from "./Results"
import { Current } from "./Current"
import { useLive } from "@/shared/live"
import { Saved } from "@/shared/SavedCourses"
import { SimulationNotice, useSimulations } from "@/shared/SimulationNotice"

export function Simulations() {
  const list = useSimulations()
  return <>
    <PageHeader title="Simulations" />
    {list.isPending ? <Loading what="your invitations" /> : list.isError ?
      <ReadError what="Simulations" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} /> :
      list.data.length ? <SimulationNotice directory /> :
        <EmptyState small title="No invitations yet">Your instructor’s invitations will appear here.</EmptyState>}
    <RecentRuns />
    <Link to="/learning/results?only=simulation" className="text-accent underline">View results</Link>
  </>
}

function RecentRuns() {
  const list=useLive<import("@/api/types").LearningHistory>(["history","recent-runs"],"/api/learn/history/page?only=simulation&limit=5")
  return <section className="panel mb-3 grid gap-3"><h2 className="section-title">Results</h2>
    {list.isPending ? <Loading what="results"/> : list.isError ? <ReadError what="Results" error={list.error} onRetry={()=>list.refetch()} retrying={list.isFetching}/> :
      list.data.items.length ? list.data.items.map(x=><Link className="flex flex-wrap justify-between gap-2 rounded-md bg-control p-3 hover:underline" key={x.key} to={"/simulations/"+x.activity}>
        <b>{x.title}</b><span className="text-accent">{new Date(x.at).toLocaleDateString()} · View result</span></Link>) :
      <p className="text-ui text-muted">Your results will appear here after a Simulation ends.</p>}
  </section>
}

const sections = [
  { id: "results", label: "Results", icon: Award },
  { id: "current", label: "Current", icon: GraduationCap },
  { id: "agenda", label: "Schedule", icon: CalendarDays },
  { id: "saved", label: "Saved", icon: Bookmark },
] as const

function Section({ id, label, icon: Icon, children }: {
  id: string; label: string; icon: LucideIcon; children: ReactNode
}) {
  return <section id={id} data-return-scope tabIndex={-1} aria-label={label} className="portfolio-section home-box">
    <h2 className="portfolio-heading"><Icon aria-hidden />{label}</h2>
    {children}
  </section>
}

function jump(id: string) {
  const target = document.getElementById(id)
  target?.focus({ preventScroll: true })
  target?.scrollIntoView()
}

export function Learning() {
  const me = useMe()
  const home = useLive<Home>(["home"], "/api/home")
  const runs = useSimulations()
  const { pathname, hash } = useLocation()
  // Old links and calendar selections open the matching section of the full record.
  const returning = useReturningToRow()
  const section = sections.find(s => hash ? hash === "#" + s.id : pathname === "/learning/" + s.id)
  useEffect(() => {
    if (!section || home.isPending || returning) return
    const active = document.activeElement
    if (active !== document.body && active?.tagName !== "H1") return
    jump(section.id)
  }, [section, home.isPending, returning])
  if (!me) return null
  const data = home.isSuccess ? home.data : undefined
  const pending = home.isPending ? <Loading what="your training" /> : null
  return <div className="portfolio">
    <header className="portfolio-cover">
      <div className="portfolio-identity">
        <Avatar email={me.email} avatar={me.avatar} size={68} />
        <div className="min-w-0">
          <h1>Portfolio</h1>
          <p className="font-semibold text-accent">{nameOf(me.email)}</p>
        </div>
        <LevelMeter xp={me.xp} />
      </div>
      <nav aria-label="Portfolio">
        {sections.map(({ id, label }) => <a key={id} href={"#" + id} onClick={e => {
          // Keep filters and the browser history entry while moving around this page.
          if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return
          e.preventDefault()
          jump(id)
        }}>{label}</a>)}
      </nav>
    </header>
    {home.isError && <ReadError what="Courses and assignments" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} />}
    {home.isError && runs.isSuccess && <SimulationNotice />}
    {runs.isError && <ReadError what="Simulations" error={runs.error} onRetry={() => runs.refetch()} retrying={runs.isFetching} />}
    <div className="portfolio-columns">
      <div className="grid min-w-0 gap-5">
        <Section {...sections[0]}><Results /></Section>
        <Section {...sections[1]}>
          {data ? <Current home={data} sims={runs} /> : pending ?? <p>Current work unavailable.</p>}
        </Section>
      </div>
      <div className="grid min-w-0 gap-5">
        <Section {...sections[2]}>
          {data ? <HomeCalendar full dates={assignmentDates(byCourse(data.assigned))} simulations={runs.isSuccess ? runs.data : []} today={data.today}
            partial={!runs.isSuccess} /> : pending ?? <p>Schedule unavailable.</p>}
        </Section>
        <Section {...sections[3]}>
          {data ? <Saved courses={data.courses} /> : pending ?? <p>Saved previews unavailable.</p>}
        </Section>
      </div>
    </div>
  </div>
}
