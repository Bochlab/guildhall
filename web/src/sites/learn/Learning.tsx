import { Link, useLocation } from "react-router"
import type { Home } from "@/api/types"
import { EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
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
    <Link to="/learning/results?only=simulation" className="text-accent underline">View results</Link>
  </>
}

export function Learning() {
  const { pathname } = useLocation()
  return <>
    <PageHeader title="My Learning" />
    {pathname.endsWith("/results") ? <Results /> : <Study section={pathname} />}
  </>
}

function Study({ section }: { section: string }) {
  const home = useLive<Home>(["home"], "/api/home")
  if (home.isPending) return <Loading what="your learning" />
  if (home.isError) return <ReadError what="My Learning" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} />
  if (section.endsWith("/agenda")) return <Agenda home={home.data} />
  return section.endsWith("/saved") ? <Saved courses={home.data.courses} /> : <Current home={home.data} />
}

function Agenda({ home }: { home: Home }) {
  const runs = useSimulations()
  return <>
    {runs.isError && <ReadError what="Simulations" error={runs.error} onRetry={() => runs.refetch()} retrying={runs.isFetching} />}
    {runs.isPending ? <Loading what="your agenda" /> :
      <HomeCalendar full dates={assignmentDates(byCourse(home.assigned))} simulations={runs.isSuccess ? runs.data : []} today={home.today} />}
  </>
}
