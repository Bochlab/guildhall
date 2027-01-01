import { Activity, Library, ScrollText, Server, SlidersHorizontal, Users } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const People = onOpen(() => import("./People"), "People")
const Organizations = onOpen(() => import("./Organizations"), "Organizations")
const Ludus = onOpen(() => import("./Ludus"), "LudusLink")
const Content = onOpen(() => import("./Content"), "Content")
const Sources = onOpen(() => import("./Sources"), "Sources")
const Images = onOpen(() => import("./Library"), "Images")
const Ansible = onOpen(() => import("./Library"), "Ansible")
const Jobs = onOpen(() => import("./Library"), "Jobs")
const Ranges = onOpen(() => import("./Ranges"), "Ranges")
const Limits = onOpen(() => import("./Settings"), "LaunchLimits")
const Publishing = onOpen(() => import("./Settings"), "Publishing")
const Simulations = onOpen(() => import("./Settings"), "Simulations")
const Records = onOpen(() => import("./Records"), "Records")
const Audit = onOpen(() => import("./Audit"), "Audit")
const Exports = onOpen(() => import("./Exports"), "Exports")
const LMSs = onOpen(() => import("./LMSs"), "LMSs")
const Health = onOpen(() => import("./Health"), "Health")

const MENU: MenuEntry[] = [
  { path: "/admin/people", label: "People", icon: Users, tabs: [{ path: "/admin/people", label: "Accounts" }, { path: "/admin/people/organizations", label: "Organizations" }] },
  { path: "/admin/ludus", label: "Ludus", icon: Server, count: true, tabs: [{ path: "/admin/ludus", label: "Connection" }, { path: "/admin/ludus/ranges", label: "Everyone's Ranges" }, { path: "/admin/ludus/content", label: "Roles and templates" }, { path: "/admin/ludus/sources", label: "Sources" }] },
  { path: "/admin/library", label: "Range Library", icon: Library, tabs: [
    { path: "/admin/library", label: "Images and templates" },
    { path: "/admin/library/ansible", label: "Ansible" },
    { path: "/admin/library/sources", label: "Sources" },
    { path: "/admin/library/jobs", label: "Jobs" },
  ] },
  { path: "/admin/settings", label: "Settings", icon: SlidersHorizontal, tabs: [{ path: "/admin/settings", label: "Limits" }, { path: "/admin/settings/forge", label: "Publishing" }, { path: "/admin/settings/simulations", label: "Simulations" }, { path: "/admin/settings/records", label: "Learning records" }, { path: "/admin/settings/lms", label: "Other LMSs" }] },
  { path: "/admin/audit", label: "Records", icon: ScrollText, tabs: [{ path: "/admin/audit", label: "Audit" }, { path: "/admin/audit/exports", label: "Exports" }] },
  { path: "/admin/health", label: "Health", icon: Activity },
]

const PAGES: SitePage[] = [
  { path: "/admin", title: "Admin", Page: Home },
  { path: "/admin/people", title: "People", Page: People, wide: true },
  { path: "/admin/people/organizations", title: "Organizations", Page: Organizations, wide: true },
  { path: "/admin/ludus", title: "Ludus", Page: Ludus },
  { path: "/admin/ludus/ranges", title: "Everyone's Ranges", Page: Ranges, wide: true },
  { path: "/admin/ludus/content", title: "Roles and templates", Page: Content, wide: true },
  { path: "/admin/ludus/sources", title: "Sources", Page: Sources, wide: true },
  { path: "/admin/library", title: "Images and templates", Page: Images, wide: true },
  { path: "/admin/library/ansible", title: "Ansible", Page: Ansible, wide: true },
  { path: "/admin/library/sources", title: "Sources", Page: Sources, wide: true },
  { path: "/admin/library/jobs", title: "Jobs", Page: Jobs, wide: true },
  { path: "/admin/settings", title: "Settings", Page: Limits },
  { path: "/admin/settings/forge", title: "Publishing", Page: Publishing },
  { path: "/admin/settings/simulations", title: "Simulations", Page: Simulations },
  { path: "/admin/settings/records", title: "Learning records", Page: Records },
  { path: "/admin/settings/lms", title: "Other LMSs", Page: LMSs },
  { path: "/admin/audit", title: "Audit", Page: Audit, wide: true },
  { path: "/admin/audit/exports", title: "Exports", Page: Exports, wide: true },
  { path: "/admin/health", title: "Health", Page: Health },
]

export default function Admin({ me }: { me: Me }) {
  return <SiteRoutes me={me} site="admin" menu={MENU} pages={PAGES} />
}
