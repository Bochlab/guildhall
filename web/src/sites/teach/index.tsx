import { Play, BookOpen, Activity, ClipboardCheck, ClipboardList, Users } from "lucide-react"
import { Navigate } from "react-router"
import type { Me } from "@/api/types"
import { isStaff } from "@/lib/sites"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const Active = onOpen(() => import("./Active"), "Active")
const Guide = onOpen(() => import("./Coaching"), "Guide")
const Classes = onOpen(() => import("./Classes"), "Classes")
const Everyone = onOpen(() => import("./Classes"), "Everyone")
const ClassPage = onOpen(() => import("./Classes"), "ClassPage")
const Assignments = onOpen(() => import("./Assignments"), "Assignments")
const AssignmentPage = onOpen(() => import("./Assignments"), "AssignmentPage")
const Courses = onOpen(() => import("./Courses"), "Courses")
const CoursePage = onOpen(() => import("./Courses"), "CoursePage")
const CoursePeople = onOpen(() => import("./Courses"), "CoursePeople")
const Designs = onOpen(() => import("./Designs"), "Designs")
const Design = onOpen(() => import("./Designs"), "Design")
const AssignmentRange = onOpen(() => import("./Range"), "AssignmentRange")
const ClassRange = onOpen(() => import("./Range"), "ClassRange")
const Reviews = onOpen(() => import("./Reviews"), "Reviews")

const Simulations = onOpen(() => import("./Simulations"), "Simulations")

const MENU: MenuEntry[] = [
  { path: "/teach/active", label: "Active", icon: Activity },
  { path: "/teach/courses", label: "Courses", icon: BookOpen },
  { path: "/teach/classes", label: "Classes", icon: Users, tabs: [{ path: "/teach/classes", label: "Classes" }, { path: "/teach/classes/everyone", label: "Everyone" }] },
  { path: "/teach/simulations", label: "Simulations", icon: Play, count: "simulations" },
  { path: "/teach/assignments", label: "Assignments", icon: ClipboardList,
    tabs: [{ path: "/teach/assignments", label: "Assigned" }, { path: "/teach/designs", label: "Range designs" }] },
  { path: "/teach/reviews", label: "Reviews", icon: ClipboardCheck, count: "teach" },
]

const PAGES: SitePage[] = [
  { path: "/teach/simulations", title: "Simulations", Page: Simulations, wide: true },
  { path: "/teach/active", title: "In progress", Page: Active, wide: true },
  { path: "/teach/courses/:slug/guide", title: "Instructor guide", Page: Guide },
  { path: "/teach", title: "Teach", Page: Home },
  { path: "/teach/classes", title: "Classes", Page: Classes, wide: true },
  { path: "/teach/classes/everyone", title: "Everyone", Page: Everyone, wide: true },
  { path: "/teach/classes/:id", title: "Class", Page: ClassPage, wide: true },
  { path: "/teach/classes/:id/ranges/:range", title: "Range", Page: ClassRange },
  { path: "/teach/assignments", title: "Assignments", Page: Assignments, wide: true },
  { path: "/teach/assignments/new", title: "Assignments", Page: Assignments, wide: true },
  { path: "/teach/assignments/:id", title: "Assignment", Page: AssignmentPage, wide: true },
  { path: "/teach/assignments/:id/ranges/:range", title: "Range", Page: AssignmentRange },
  { path: "/teach/courses", title: "Courses", Page: Courses, wide: true },
  { path: "/teach/courses/:slug", title: "Course", Page: CoursePage },
  { path: "/teach/courses/:slug/people", title: "Course", Page: CoursePeople, wide: true },
  { path: "/teach/courses/:slug/people/:person", title: "Course", Page: CoursePeople, wide: true },
  { path: "/teach/designs", title: "Range designs", Page: Designs, wide: true },
  { path: "/teach/designs/:slug", title: "Range design", Page: Design },
  { path: "/teach/reviews", title: "Reviews", Page: Reviews, wide: true },
  { path: "/teach/reviews/:assignment/:person", title: "Reviews", Page: Reviews, wide: true },
]

// A trainer runs the Simulations of their Work Roles here, and reads nothing of Classes, grades or other people's work.
const TRAINER: SitePage[] = [...PAGES.filter((p) => p.path === "/teach/simulations"), { path: "/teach", title: "Teach", Page: () => <Navigate to="/teach/simulations" replace /> }]

export default function Teach({ me }: { me: Me }) {
  const staff = isStaff(me)
  return <SiteRoutes me={me} site="teach" home={staff} menu={staff ? MENU : MENU.filter((m) => m.path === "/teach/simulations")} pages={staff ? PAGES : TRAINER} />
}
