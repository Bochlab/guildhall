import { CourseContent, CourseHead, CourseList, useCourse } from "@/shared/Course"
import { DesignList, DesignPage } from "@/shared/Designs"

const COURSES = "/forge/library/courses"
const DESIGNS = "/forge/library/designs"

/** Every Course with a release, to read and download. */
export const Courses = () => <CourseList base={COURSES} title="Courses" line="Every Course with a release: read what is live and what was, and download it." />

export function CoursePage() {
  const k = useCourse(COURSES)
  return <CourseHead k={k}>{k.c && <CourseContent key={k.c.id} k={k} c={k.c} />}</CourseHead>
}

export const Designs = () => <DesignList base={DESIGNS} title="Range designs" line="Every Range design with a release: what each builds and what it needs on Ludus." />

export const Design = () => <DesignPage base={DESIGNS} />
