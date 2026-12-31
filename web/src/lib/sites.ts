import type { Me, Status, Waiting } from "@/api/types"

export type Site = "learn" | "arena" | "teach" | "org" | "forge" | "admin"

/** The six sites of Guildhall: what people call each, its home, and the role that opens it. Who may enter comes from the
 * server (Me.sites), which asks the same guards as the API behind each site. */
export const SITES: Record<Site, { name: string; path: string; role: string }> = {
  learn: { name: "Learn", path: "/", role: "learner" },
  arena: { name: "Arena", path: "/arena", role: "learner" },
  teach: { name: "Teach", path: "/teach", role: "instructor" },
  org: { name: "Org", path: "/org", role: "owner" },
  forge: { name: "Forge", path: "/forge", role: "author" },
  admin: { name: "Admin", path: "/admin", role: "admin" },
}

/** Whether pathname is path or a page below it. */
export const within = (path: string, pathname: string) => pathname === path || pathname.startsWith(path === "/" ? path : `${path}/`)

/** The site an address belongs to: Learn has every address the others do not. */
export const siteOf = (pathname: string): Site => (["arena", "teach", "org", "forge", "admin"] as const).find((s) => within(SITES[s].path, pathname)) ?? "learn"

/** The roles as people read them. */
export const ROLE: Record<string, string> = { learner: "Learner", instructor: "Instructor", trainer: "Trainer", owner: "Owner", author: "Author", admin: "Admin" }

/** The roles somebody works with now, in words: also Owner and Trainer, which are of one Organization or Work Role. */
export const roleOfMe = (me: Me) => {
  if (me.viewAs) return ROLE[me.viewAs]
  const all = (me.roles.includes("admin") ? ["admin"] : me.roles.filter((r) => r !== "learner")).map((r) => ROLE[r])
  return all.length > 1 ? `${all.slice(0, -1).join(", ")} and ${all.at(-1)}` : all[0] ?? ROLE.learner
}

/** Whether they work as an Instructor or an Admin now. A trainer opens Teach for the Simulations of their Work Roles alone. */
export const isStaff = (me: Me | undefined) => !!me && (me.viewAs ? me.viewAs === "instructor" || me.viewAs === "admin" : me.roles.includes("instructor") || me.roles.includes("admin"))

export const mayEnter = (me: Me | undefined, site: Site) => !!me?.sites.includes(site)

/** How much waits for the person on a site: for an Admin, a Ludus that Guildhall cannot use. */
export const waitingOn = (site: Site, waiting?: Waiting, status?: Status) =>
  site === "learn" || site === "arena" ? 0 : site === "admin" ? Number(!!status && !status.ludusVersion) : site === "teach" ? (waiting?.teach ?? 0) + (waiting?.simulations ?? 0) : waiting?.[site] ?? 0
