import { IdCard, Network, Users } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const Teams = onOpen(() => import("./Teams"), "Teams")
const Roles = onOpen(() => import("./Roles"), "Roles")
const Role = onOpen(() => import("./Role"), "Role")
const People = onOpen(() => import("./People"), "People")

const ROLES: MenuEntry = { path: "/org/roles", label: "Work Roles", icon: IdCard }
// A trainer decides in their Work Roles, and reads nothing of the teams and people.
const MENU: MenuEntry[] = [{ path: "/org/teams", label: "Teams", icon: Network }, ROLES, { path: "/org/people", label: "People", icon: Users }]

const PAGES: SitePage[] = [
  { path: "/org", title: "Org", Page: Home, wide: true },
  { path: "/org/teams", title: "Teams", Page: Teams, wide: true },
  { path: "/org/roles", title: "Work Roles", Page: Roles, wide: true },
  { path: "/org/roles/:id", title: "Work Role", Page: Role, wide: true },
  { path: "/org/people", title: "People", Page: People, wide: true },
]

export default function Org({ me }: { me: Me }) {
  const owner = me.viewAs ? me.viewAs === "owner" || me.viewAs === "admin" : me.roles.includes("owner")
  return <SiteRoutes me={me} site="org" menu={owner ? MENU : [ROLES]} pages={owner ? PAGES : PAGES.filter((p) => !/teams|people/.test(p.path))} />
}
