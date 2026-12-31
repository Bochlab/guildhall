import { Layers, Route, Library as Books, Network, Send } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const Paths = onOpen(() => import("./Paths"), "Paths")
const Projects = onOpen(() => import("./Projects"), "Projects")
const Ranges = onOpen(() => import("./Projects"), "Ranges")
const Project = onOpen(() => import("./Project"), "ForgeProject")
const Preview = onOpen(() => import("./Preview"), "PreviewPage")
const PreviewPlay = onOpen(() => import("./Preview"), "PreviewActivity")
const Courses = onOpen(() => import("./Library"), "Courses")
const CoursePage = onOpen(() => import("./Library"), "CoursePage")
const Designs = onOpen(() => import("./Library"), "Designs")
const Design = onOpen(() => import("./Library"), "Design")
const ReadyPage = onOpen(() => import("./Ready"), "ReadyPage")
const Releases = onOpen(() => import("./Releases"), "Releases")

const Scenarios = onOpen(() => import("./Scenarios"), "Scenarios")

const MENU: MenuEntry[] = [
  { path: "/forge/projects", label: "Courses", icon: Books, also: ["/forge/preview"], tabs: [{ path: "/forge/projects", label: "Course cards" }, { path: "/forge/library/courses", label: "All versions" }, { path: "/forge/library/designs", label: "Range designs" }, { path: "/forge/library/ready", label: "Ready-made" }] },
  { path: "/forge/paths", label: "Paths", icon: Route },
  { path: "/forge/ranges", label: "Ranges", icon: Network },
  { path: "/forge/scenarios", label: "Scenarios", icon: Layers },
  { path: "/forge/releases", label: "Releases", icon: Send, count: true },
]

const PAGES: SitePage[] = [
  { path: "/forge/scenarios", title: "Scenarios", Page: Scenarios, wide: true },
  { path: "/forge/paths", title: "Paths", Page: Paths, wide: true },
  { path: "/forge", title: "Forge", Page: Home },
  { path: "/forge/projects", title: "Courses", Page: Projects, wide: true },
  { path: "/forge/projects/:id", title: "Project", Page: Project, wide: true },
  { path: "/forge/preview/:id", title: "Preview", Page: Preview },
  { path: "/forge/preview/:id/:unit", title: "Preview activity", Page: PreviewPlay },
  { path: "/forge/ranges", title: "Ranges", Page: Ranges, wide: true },
  { path: "/forge/library/courses", title: "Courses", Page: Courses, wide: true },
  { path: "/forge/library/courses/:slug", title: "Course", Page: CoursePage },
  { path: "/forge/library/designs", title: "Range designs", Page: Designs, wide: true },
  { path: "/forge/library/designs/:slug", title: "Range design", Page: Design },
  { path: "/forge/library/ready", title: "Ready-made", Page: ReadyPage },
  { path: "/forge/releases", title: "Releases", Page: Releases, wide: true },
]

export default function ForgeSite({ me }: { me: Me }) {
  return <SiteRoutes me={me} site="forge" menu={MENU} pages={PAGES} />
}
