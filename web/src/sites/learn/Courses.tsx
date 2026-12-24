import { useQuery } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { LearnCourse, Me } from "@/api/types"
import { Loading, PageHeader, ReadError } from "@/components/ui"
import { LEARN_LINE } from "@/lib/course"
import { mayEnter } from "@/lib/sites"
import { CourseCard, CourseCards, EmptyCourses } from "@/shared/CourseCard"
import { CARDS } from "@/shared/Design"

/** The Courses and Exams a person may take, as cards. CTFs are in the Arena. */
export function LearnCourses() {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const list = useQuery({ queryKey: ["learn"], queryFn: () => api<LearnCourse[]>("/api/learn/courses?style=course&style=exam") })
  const all = list.data ?? []
  const staff = mayEnter(me, "teach")
  return (
    <>
      <PageHeader title="Courses" line={LEARN_LINE} />
      {list.isError && <ReadError what="Your Courses" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="your Courses" />}
      {list.isSuccess && all.length === 0 && <EmptyCourses me={me} />}
      {all.length > 0 && <CourseCards all={all} noun="Courses">{(shown) => <ul className={CARDS} aria-label="Courses">{shown.map((c) => <CourseCard key={c.slug} c={c} staff={staff} />)}</ul>}</CourseCards>}
    </>
  )
}
