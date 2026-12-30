import { Link, useLocation } from "react-router"
import type { Home } from "@/api/types"
import { EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { courseHref } from "@/lib/course"
import { byCourse, hrefOf } from "@/lib/home"
import { useLive } from "@/shared/live"
import { useSaved } from "@/shared/SavedCourses"
import { SimulationNotice, useSimulations } from "@/shared/SimulationNotice"

export function Simulations() {
  const list = useSimulations()
  return <>
    <PageHeader title="Simulations" />
    {list.isPending ? <Loading what="your invitations" /> : list.isError ?
      <ReadError what="Simulations" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} /> :
      list.data.length ? <SimulationNotice home /> :
        <EmptyState small title="No invitations yet">Your instructor’s invitations will appear here.</EmptyState>}
    <Link to="/learning/results" className="text-accent underline">View results</Link>
  </>
}

export function Learning() {
  const { pathname } = useLocation()
  const home = useLive<Home>(["home"], "/api/home")
  const saved = useSaved()
  const current = pathname === "/learning"
  const later = pathname.endsWith("/saved")
  const rows = current ? byCourse(home.data?.assigned ?? []).map(([a]) => ({ href: hrefOf(a), title: a.title })) :
    home.data?.courses?.filter(c => later ? saved.saved(c.id) : c.status === "passed").map(c => ({ href: courseHref(c.slug), title: c.title })) ?? []
  return <>
    <PageHeader title="My Learning" />
    {home.isPending ? <Loading what="your learning" /> : home.isError ?
      <ReadError what="My Learning" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} /> :
      rows.length ? <ul className="rows">{rows.map((r,i) => <li key={i}><Link className="way" to={r.href}>{r.title}</Link></li>)}</ul> :
        <EmptyState small title={current ? "No current work" : later ? "Nothing saved yet" : "No results yet"}>
          {current ? "Start a Course or check back for assignments." : later ? "Save a Course or Path to preview it later." : "Your completed work will appear here."}
          {" "}<Link to="/courses" className="text-accent underline">Browse Courses</Link>
        </EmptyState>}
  </>
}
