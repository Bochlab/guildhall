import { BookOpen, Crosshair, GraduationCap, Network, Route, UserRound } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const Learning = onOpen(() => import("./Learning"), "Learning")
const Simulations = onOpen(() => import("./Learning"), "Simulations")
const tabs = [
  { path: "/learning", label: "Current" },
  { path: "/learning/saved", label: "Saved" },
  { path: "/learning/results", label: "Results" },
  { path: "/learning/agenda", label: "Agenda" },
]
const LearnCourses = onOpen(() => import("./Courses"), "LearnCourses")
const LearnCoursePage = onOpen(() => import("@/shared/LearnCourse"), "LearnCoursePage")
const Activity = onOpen(() => import("@/shared/LearnActivity"), "Activity")
const Explore = onOpen(() => import("./Explore"), "Explore")
const Paths = onOpen(() => import("./Paths"), "Paths")
const Campaign = onOpen(() => import("./Campaign"), "Campaign")
const Ranges = onOpen(() => import("./Ranges"), "Ranges")
const Profile = onOpen(() => import("./Profile"), "Profile")

const MENU: MenuEntry[] = [
  { path: "/learning", label: "My Learning", icon: BookOpen, tabs },
  { path: "/courses", label: "Courses", icon: GraduationCap },
  { path: "/campaigns", label: "Paths", icon: Route },
  { path: "/simulations", label: "Simulations", icon: Crosshair },
  { path: "/ranges", label: "Ranges", icon: Network },
  { path: "/profile", label: "Profile", icon: UserRound },
]

const PAGES: SitePage[] = [
  ...tabs.map(({ path }) => ({ path, title: "My Learning", Page: Learning })),
  { path: "/simulations", title: "Simulations", Page: Simulations },
  { path: "/", title: "Home", Page: Home },
  { path: "/campaigns", title: "Paths", Page: Paths },
  { path: "/campaigns/explore/:key", title: "Path", Page: Explore },
  { path: "/campaigns/:id", title: "Campaign", Page: Campaign },
  { path: "/courses", title: "Courses", Page: LearnCourses, wide: true },
  { path: "/courses/:slug", title: "Course", Page: LearnCoursePage },
  { path: "/courses/:slug/:unit", title: "Activity", Page: Activity },
  { path: "/ranges", title: "Ranges", Page: Ranges, wide: true },
  { path: "/profile", title: "Profile", Page: Profile },
]

export default function Learn({ me }: { me: Me }) {
  return <SiteRoutes me={me} site="learn" menu={MENU} pages={PAGES} />
}
