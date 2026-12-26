import { Activity, ScrollText, Server, SlidersHorizontal, Users } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const People = onOpen(() => import("./People"), "People")
const Ludus = onOpen(() => import("./Ludus"), "LudusLink")
const Content = onOpen(() => import("./Content"), "Content")
const Sources = onOpen(() => import("./Sources"), "Sources")
const Ranges = onOpen(() => import("./Ranges"), "Ranges")
const Limits = onOpen(() => import("./Settings"), "LaunchLimits")
const Publishing = onOpen(() => import("./Settings"), "Publishing")
const Records = onOpen(() => import("./Records"), "Records")
const Audit = onOpen(() => import("./Audit"), "Audit")
const Exports = onOpen(() => import("./Exports"), "Exports")
const LMSs = onOpen(() => import("./LMSs"), "LMSs")
const Health = onOpen(() => import("./Health"), "Health")

const MENU: MenuEntry[] = [
  { path: "/admin/people", label: "People", icon: Users },
  { path: "/admin/ludus", label: "Ludus", icon: Server, count: true, tabs: [{ path: "/admin/ludus", label: "Connection" }, { path: "/admin/ludus/ranges", label: "Everyone's Ranges" }, { path: "/admin/ludus/content", label: "Roles and templates" }, { path: "/admin/ludus/sources", label: "Sources" }] },
  { path: "/admin/settings", label: "Settings", icon: SlidersHorizontal, tabs: [{ path: "/admin/settings", label: "Limits" }, { path: "/admin/settings/forge", label: "Publishing" }, { path: "/admin/settings/records", label: "Learning records" }, { path: "/admin/settings/lms", label: "Other LMSs" }] },
  { path: "/admin/audit", label: "Records", icon: ScrollText, tabs: [{ path: "/admin/audit", label: "Audit" }, { path: "/admin/audit/exports", label: "Exports" }] },
  { path: "/admin/health", label: "Health", icon: Activity },
]

const PAGES: SitePage[] = [
  { path: "/admin", title: "Admin", Page: Home },
  { path: "/admin/people", title: "People", Page: People, wide: true },
  { path: "/admin/ludus", title: "Ludus", Page: Ludus },
  { path: "/admin/ludus/ranges", title: "Everyone's Ranges", Page: Ranges, wide: true },
  { path: "/admin/ludus/content", title: "Roles and templates", Page: Content, wide: true },
  { path: "/admin/ludus/sources", title: "Sources", Page: Sources, wide: true },
  { path: "/admin/settings", title: "Settings", Page: Limits },
  { path: "/admin/settings/forge", title: "Publishing", Page: Publishing },
  { path: "/admin/settings/records", title: "Learning records", Page: Records },
  { path: "/admin/settings/lms", title: "Other LMSs", Page: LMSs },
  { path: "/admin/audit", title: "Audit", Page: Audit, wide: true },
  { path: "/admin/audit/exports", title: "Exports", Page: Exports, wide: true },
  { path: "/admin/health", title: "Health", Page: Health },
]

export default function Admin({ me }: { me: Me }) {
  return <SiteRoutes me={me} site="admin" menu={MENU} pages={PAGES} />
}
