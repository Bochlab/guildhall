import { BadgeCheck, ClipboardList, Gauge } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"
import { runsOne } from "./parts"

const Management = onOpen(() => import("./Management"), "Management")
const Requests = onOpen(() => import("./Requests"), "Requests")
const Teams = onOpen(() => import("./Teams"), "Teams")
const Qualifications = onOpen(() => import("./Qualifications"), "Qualifications")
const Qualification = onOpen(() => import("./Qualification"), "Qualification")
const Skillbook = onOpen(() => import("./Skillbook"), "Skillbook")
const OnTheWay = onOpen(() => import("./OnTheWay"), "OnTheWay")
const Readiness = onOpen(() => import("./Readiness"), "Readiness")
const Profile = onOpen(() => import("./Profile"), "Profile")
const Team = onOpen(() => import("./Team"), "Team")
const People = onOpen(() => import("./People"), "People")

// Everybody in an Organization looks at it. Who trains answers requests, and all that changes it is under Management.
const LOOK: MenuEntry[] = [{ path: "/org/qualifications", label: "Qualifications", icon: BadgeCheck }, { path: "/org/readiness", label: "Readiness", icon: Gauge }]
const TRAINER: MenuEntry[] = [...LOOK, { path: "/org/manage", label: "Requests", icon: ClipboardList, count: "org" }]
const OWNER: MenuEntry[] = [...LOOK, { path: "/org/manage", label: "Management", icon: ClipboardList, count: "org", tabs: [{ path: "/org/manage", label: "Overview" }, { path: "/org/people", label: "People" }, { path: "/org/teams", label: "Teams" }] }]

const PAGES: SitePage[] = [
  { path: "/org", title: "Org", Page: Home, wide: true },
  { path: "/org/qualifications", title: "Qualifications", Page: Qualifications, wide: true },
  { path: "/org/qualifications/:id", title: "Qualification", Page: Qualification, wide: true },
  { path: "/org/qualifications/:id/skillbook", title: "Skillbook", Page: Skillbook, wide: true },
  { path: "/org/qualifications/:id/people/:person", title: "On the way", Page: OnTheWay, wide: true },
  { path: "/org/people/:person", title: "Profile", Page: Profile, wide: true },
  { path: "/org/readiness", title: "Readiness", Page: Readiness, wide: true },
]
const MANAGE: SitePage[] = [
  { path: "/org/manage", title: "Management", Page: Management, wide: true },
  { path: "/org/people", title: "People", Page: People, wide: true },
  { path: "/org/teams", title: "Teams", Page: Teams, wide: true },
  { path: "/org/teams/:id", title: "Team", Page: Team, wide: true },
]
const ANSWER: SitePage[] = [{ path: "/org/manage", title: "Requests", Page: Requests, wide: true }]

export default function Org({ me }: { me: Me }) {
  const trains = me.viewAs ? me.viewAs === "trainer" : me.roles.includes("trainer")
  const [menu, more] = runsOne(me) ? [OWNER, MANAGE] : trains ? [TRAINER, ANSWER] : [LOOK, []]
  return <SiteRoutes me={me} site="org" menu={menu} pages={[...PAGES, ...more]} />
}
