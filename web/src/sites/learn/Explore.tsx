import { Bookmark, BookmarkCheck } from "lucide-react"
import { Link, useParams } from "react-router"
import type { Home } from "@/api/types"
import { Button, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { courseHref, STANDING } from "@/lib/course"
import { pathInfo, studyPaths, type StudyPath } from "@/lib/paths"
import { CourseArt } from "@/shared/Art"
import { useLive } from "@/shared/live"
import type { Stop } from "@/shared/PathMap"
import { useLearnCourse } from "@/shared/RangeUnit"
import { StorageError, useSaved } from "@/shared/SavedCourses"
import { useTrail } from "@/shared/trail"
import { useWay, Way } from "@/shared/WayView"
import { CampaignProgress, Step } from "./Campaign"
import { PathFacts } from "./PathFacts"
import { CampaignCurrent } from "./CampaignCurrent"

export function Explore() {
  const { key } = useParams()
  const home = useLive<Home>(["home"], "/api/home")
  const path = studyPaths(home.isSuccess ? home.data.courses : []).find((p) => p.key === key)
  useTrail(path?.title)
  if (home.isSuccess && path) return <PathDetail key={path.key} path={path} />
  return <>
    <PageHeader title="Path" />
    {home.isPending ? <Loading what="the path" /> : home.isError ?
      <ReadError what="This path" error={home.error} onRetry={() => home.refetch()} retrying={home.isFetching} /> :
      <Note tone="warn">This path has changed or is no longer available. <Link to="/campaigns">Browse Paths</Link></Note>}
  </>
}

function PathDetail({ path }: { path: StudyPath }) {
  const { saved, toggle, error } = useSaved()
  const [map, choice] = useWay()
  const steps = path.courses.map((c, i) => ({ ...c, position: i + 1, locked: false }))
  const here = steps.find((s) => s.status !== "passed")
  const course = useLearnCourse(here?.slug ?? "", !!here)
  const c = course.isSuccess && course.data.id === here?.id && course.data.public ? course.data : undefined
  const done = steps.filter((s) => s.status === "passed").length
  const stops = steps.map((s): Stop => ({
    key: s.slug, title: s.title, says: STANDING[s.status]?.[0] ?? "", to: courseHref(s.slug),
    state: s.status === "passed" ? "done" : s === here ? "here" : "open",
  }))
  const label = `${path.title}: Courses in order`
  const current = here && (course.isError ? <ReadError what="This Course" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} /> :
    <CampaignCurrent c={c} title={here.title} to={courseHref(here.slug)} loading={course.isPending} compact={map} />)
  return <div className="campaign">
    <section className="campaign-hero" aria-label="About this path">
      <CourseArt c={c} className="campaign-hero-art" />
      <div className="campaign-hero-title">
        <span className="slot-label">Self-paced path</span>
        <h1>{path.title}</h1>
        <Button variant="normal" onClick={() => toggle(path.key)}>
          {saved(path.key) ? <><BookmarkCheck aria-hidden />Remove from saved</> : <><Bookmark aria-hidden />Save path</>}
        </Button>
        <p className="text-small" role="status">{saved(path.key) ? <Link className="underline" to="/learning/saved">Saved to Portfolio in this browser.</Link> : "Take these Courses in any order."}</p>
        {error && <StorageError />}
      </div>
      <CampaignProgress label="Path progress" done={done} total={steps.length} position={here?.position} progress={c?.progress} />
    </section>
    <div className="campaign-overview">
      <div><h2 className="section-title">Learning goal</h2>
        <p className="mt-1 text-ui text-muted">{steps.at(-1)?.goal || path.title}</p>
        <p className="mt-1 text-small">Every Course is open. {here ? `Next suggested · ${here.title}` : "All Courses passed."}</p>
      </div>
      <PathFacts info={pathInfo(path.courses)} />
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="section-title">Suggested order</h2>{choice}</div>
    {map ? <><Way stops={stops} label={label} />{current}</> :
      <ol className="campaign-timeline" role="list" aria-label={label}>
        {steps.map((s) => <Step key={s.id} s={s} steps={steps} here={s === here} passed={s.status === "passed"} to={courseHref(s.slug)} c={s === here ? c : undefined}>
          {s === here && current}
        </Step>)}
      </ol>}
  </div>
}
