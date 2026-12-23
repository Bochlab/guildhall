import { useQuery } from "@tanstack/react-query"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { LearnCourse, Me } from "@/api/types"
import { Button, EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { LEARN_LINE } from "@/lib/course"
import { mayEnter } from "@/lib/sites"
import { CourseCard, CourseCards } from "@/shared/CourseCard"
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
      {list.isSuccess && all.length === 0 && (
        <EmptyState art="/art/empty-blueprints.png" title="No Courses yet"
          action={staff && <Button asChild><Link to="/teach/courses">Open Courses in Teach</Link></Button>}>
          {staff
            ? "A Course shows up here once it is assigned to you, or Public. An Admin makes a Course Public in Teach."
            : "When an Instructor assigns you a Course, or an Admin makes one Public for everyone, it shows up here."}
        </EmptyState>
      )}
      {all.length > 0 && <CourseCards all={all} noun="Courses">{(shown) => <ul className={CARDS} aria-label="Courses">{shown.map((c) => <CourseCard key={c.slug} c={c} staff={staff} />)}</ul>}</CourseCards>}
    </>
  )
}
