import type { Me, Status, Waiting } from "@/api/types"

export type Site = "learn" | "arena" | "teach" | "forge" | "admin"

/** The five sites of Guildhall: what people call each, its home, and the role that opens it. Who may enter comes from the
 * server (Me.sites), which asks the same guards as the API behind each site. */
export const SITES: Record<Site, { name: string; path: string; role: string }> = {
  learn: { name: "Learn", path: "/", role: "learner" },
  arena: { name: "Arena", path: "/arena", role: "learner" },
  teach: { name: "Teach", path: "/teach", role: "instructor" },
  forge: { name: "Forge", path: "/forge", role: "author" },
  admin: { name: "Admin", path: "/admin", role: "admin" },
}

/** Whether pathname is path or a page below it. */
export const within = (path: string, pathname: string) => pathname === path || pathname.startsWith(path === "/" ? path : `${path}/`)

/** The site an address belongs to: Learn has every address the others do not. */
export const siteOf = (pathname: string): Site => (["arena", "teach", "forge", "admin"] as const).find((s) => within(SITES[s].path, pathname)) ?? "learn"

/** The roles as people read them. */
export const ROLE: Record<string, string> = { learner: "Learner", instructor: "Instructor", author: "Author", admin: "Admin" }

export const mayEnter = (me: Me | undefined, site: Site) => !!me?.sites.includes(site)

/** How much waits for the person on a site: for an Admin, a Ludus that Guildhall cannot use. */
export const waitingOn = (site: Site, waiting?: Waiting, status?: Status) =>
  site === "learn" || site === "arena" ? 0 : site === "admin" ? Number(!!status && !status.ludusVersion) : waiting?.[site] ?? 0
