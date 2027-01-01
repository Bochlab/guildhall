import { useQuery } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { Link, useParams } from "react-router"
import { api } from "@/api/client"
import type { CourseTrainee, TeachingCounts } from "@/api/types"
import { Button, Loading, nameOf, ReadError } from "@/components/ui"
import { CourseContent, CourseHead, CourseList, type OpenCourse, useCourse } from "@/shared/Course"
import { useLive } from "@/shared/live"
import { useTrail } from "@/shared/trail"
import { CourseTrainees } from "./Progress"

const BASE = "/teach/courses"

/** How far people are in each Course and each Class, for the cards. Without it they stand as they are. */
export const useCounts = () => useLive<TeachingCounts>(["teaching-counts"], "/api/teaching/counts").data

/** The Courses that can be given to people. */
export function Courses() {
  const counts = useCounts()
  return <CourseList base={BASE} published title="Courses" counts={counts && new Map(counts.courses.map((c) => [c.slug, c]))} />
}

const guideTab = (k: OpenCourse) => k.c?.wasLive && k.c.style !== "exam" ? [{ part: "/guide", label: "Instructor guide", here: false }] : []

const Assign = ({ slug }: { slug: string }) => <Button asChild><Link to={`/teach/assignments/new?course=${encodeURIComponent(slug)}`}><Plus aria-hidden /> New Assignment</Link></Button>

/** Everyone taking the Course open here, across its versions. */
const useTrainees = (k: OpenCourse) => useQuery({ queryKey: ["course-trainees", k.c?.id], queryFn: () => api<CourseTrainee[]>(`/api/courses/${k.c!.id}/trainees`), enabled: !!k.c })

export function CoursePage() {
  const k = useCourse(BASE)
  const n = useTrainees(k).data?.length
  return <CourseHead k={k} action={<Assign slug={k.slug} />} tabs={[{ part: "", label: "Content", here: true }, { part: "/people", label: "People", n, here: false }, ...guideTab(k)]}>{k.c && <CourseContent key={k.c.id} k={k} c={k.c} />}</CourseHead>
}

/** Who takes the Course, or one of them with their evidence. */
export function CoursePeople() {
  const k = useCourse(BASE)
  const list = useTrainees(k)
  const person = Number(useParams().person) || null
  const who = list.data?.find((p) => p.id === person)
  // From a person the breadcrumb leads back to the list, and to their name in it.
  useTrail(k.c && (person ? { name: k.c.title, to: k.at("/people"), state: { from: person } } : k.c.title), who && nameOf(who.email))
  return (
    <CourseHead k={k} action={<Assign slug={k.slug} />} tabs={[{ part: "", label: "Content", here: false }, { part: "/people", label: "People", n: list.data?.length, here: true }, ...guideTab(k)]}>
      {list.isError && <ReadError what="Who is taking it" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-3" />}
      {list.isPending && <Loading what="who is taking it" />}
      {list.data && k.c && <CourseTrainees k={k} c={k.c} list={list.data} person={person} />}
    </CourseHead>
  )
}
