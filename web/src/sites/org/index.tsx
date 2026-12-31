import { ClipboardList, IdCard, Users } from "lucide-react"
import type { Me } from "@/api/types"
import { type MenuEntry, onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"

const Teams = onOpen(() => import("./Teams"), "Teams")
const Management = onOpen(() => import("./Management"), "Management")
const Trainer = onOpen(() => import("./Trainer"), "Trainer")
const Roles = onOpen(() => import("./Roles"), "Roles")
const Role = onOpen(() => import("./Role"), "Role")
const People = onOpen(() => import("./People"), "People")

const ROLES: MenuEntry = { path: "/org/roles", label: "Work Roles", icon: IdCard }
// An Owner's Home is the Organization with its teams. A trainer's is what waits for them: they decide in their Work Roles,
// and read nothing of the teams and people.
const MENU: MenuEntry[] = [ROLES, { path: "/org/people", label: "People", icon: Users }, { path: "/org/manage", label: "Management", icon: ClipboardList, count: "org" }]

const SHARED: SitePage[] = [
  { path: "/org/roles", title: "Work Roles", Page: Roles, wide: true },
  { path: "/org/roles/:id", title: "Work Role", Page: Role, wide: true },
]
const OWNER: SitePage[] = [
  { path: "/org", title: "Org", Page: Teams, wide: true },
  ...SHARED,
  { path: "/org/people", title: "People", Page: People, wide: true },
  { path: "/org/manage", title: "Management", Page: Management, wide: true },
]
const TRAINER: SitePage[] = [{ path: "/org", title: "Org", Page: Trainer, wide: true }, ...SHARED]

export default function Org({ me }: { me: Me }) {
  const owner = me.viewAs ? me.viewAs === "owner" || me.viewAs === "admin" : me.roles.includes("owner")
  return <SiteRoutes me={me} site="org" menu={owner ? MENU : [ROLES]} pages={owner ? OWNER : TRAINER} />
}
