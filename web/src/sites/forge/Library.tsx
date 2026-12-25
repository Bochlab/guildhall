import { CourseContent, CourseHead, CourseList, useCourse } from "@/shared/Course"
import { DesignList, DesignPage } from "@/shared/Designs"

const COURSES = "/forge/library/courses"
const DESIGNS = "/forge/library/designs"

/** Every Course with a release, to read and download. */
export const Courses = () => <CourseList base={COURSES} title="Courses" />

export function CoursePage() {
  const k = useCourse(COURSES)
  return <CourseHead k={k}>{k.c && <CourseContent key={k.c.id} k={k} c={k.c} />}</CourseHead>
}

export const Designs = () => <DesignList base={DESIGNS} title="Range designs" />

export const Design = () => <DesignPage base={DESIGNS} />
