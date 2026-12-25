import { GraduationCap, Network, UserRound } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const LearnCourses = onOpen(() => import("./Courses"), "LearnCourses")
const LearnCoursePage = onOpen(() => import("@/shared/LearnCourse"), "LearnCoursePage")
const Activity = onOpen(() => import("@/shared/LearnActivity"), "Activity")
const Campaign = onOpen(() => import("./Campaign"), "Campaign")
const Ranges = onOpen(() => import("./Ranges"), "Ranges")
const Profile = onOpen(() => import("./Profile"), "Profile")

const MENU: MenuEntry[] = [
  { path: "/courses", label: "Courses", icon: GraduationCap },
  { path: "/ranges", label: "Ranges", icon: Network },
  { path: "/profile", label: "Profile", icon: UserRound },
]

const PAGES: SitePage[] = [
  { path: "/", title: "Home", Page: Home },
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
