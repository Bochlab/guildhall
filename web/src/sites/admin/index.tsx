import { Activity, Server, SlidersHorizontal, Users } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const People = onOpen(() => import("./People"), "People")
const Ludus = onOpen(() => import("./Ludus"), "LudusLink")
const Content = onOpen(() => import("./Content"), "Content")
const Ranges = onOpen(() => import("./Ranges"), "Ranges")
const Limits = onOpen(() => import("./Settings"), "LaunchLimits")
const Publishing = onOpen(() => import("./Settings"), "Publishing")
const Appearance = onOpen(() => import("./Settings"), "Appearance")
const Records = onOpen(() => import("./Records"), "Records")
const LMSs = onOpen(() => import("./LMSs"), "LMSs")
const Health = onOpen(() => import("./Health"), "Health")

const MENU: MenuEntry[] = [
  { path: "/admin/people", label: "People", icon: Users },
  { path: "/admin/ludus", label: "Ludus", icon: Server, count: true, tabs: [{ path: "/admin/ludus", label: "Connection" }, { path: "/admin/ludus/ranges", label: "Everyone's Ranges" }, { path: "/admin/ludus/content", label: "Roles and templates" }] },
  { path: "/admin/settings", label: "Settings", icon: SlidersHorizontal, tabs: [{ path: "/admin/settings", label: "Limits" }, { path: "/admin/settings/forge", label: "Publishing" }, { path: "/admin/settings/records", label: "Learning records" }, { path: "/admin/settings/lms", label: "Other LMSs" }, { path: "/admin/settings/appearance", label: "Appearance" }] },
  { path: "/admin/health", label: "Health", icon: Activity },
]

const PAGES: SitePage[] = [
  { path: "/admin", title: "Admin", Page: Home },
  { path: "/admin/people", title: "People", Page: People, wide: true },
  { path: "/admin/ludus", title: "Ludus", Page: Ludus },
  { path: "/admin/ludus/ranges", title: "Everyone's Ranges", Page: Ranges, wide: true },
  { path: "/admin/ludus/content", title: "Roles and templates", Page: Content, wide: true },
  { path: "/admin/settings", title: "Settings", Page: Limits },
  { path: "/admin/settings/forge", title: "Publishing", Page: Publishing },
  { path: "/admin/settings/appearance", title: "Appearance", Page: Appearance },
  { path: "/admin/settings/records", title: "Learning records", Page: Records },
  { path: "/admin/settings/lms", title: "Other LMSs", Page: LMSs },
  { path: "/admin/health", title: "Health", Page: Health },
]

export default function Admin({ me }: { me: Me }) {
  return <SiteRoutes me={me} site="admin" menu={MENU} pages={PAGES} />
}
