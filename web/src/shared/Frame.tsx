import { useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowLeft, Building2, GraduationCap, Hammer, House, LogOut, type LucideIcon, School, Swords, Wrench } from "lucide-react"
import { type ComponentType, lazy, Suspense, useEffect, useState } from "react"
import { Link, matchPath, Navigate, Outlet, Route, Routes, useLocation, useNavigationType } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Me, Range, Status, Waiting } from "@/api/types"
import { Avatar, Button, Loading, nameOf, Note, PlainHTTPBanner, useLogout } from "@/components/ui"
import { loginPath } from "@/lib/signin"
import { levelProgress } from "@/lib/level"
import { mayEnter, type Site, SITES, waitingOn, within, roleOfMe } from "@/lib/sites"
import { useLive, useNews } from "./live"
import { mayExtend } from "@/lib/countdown"
import { Expiring } from "./Expiring"
import { SimulationNotice } from "./SimulationNotice"
import { Ready } from "./Ready"
import { useOpened, useReturn } from "./place"
import { type Step, Trail } from "./trail"
import { ViewAs } from "./ViewAs"

/** A page of a site: its address, what the browser's tab calls it, and what draws it. A page is as wide as is good
 * to read and fill in, and a wide one, such as a table, cards or the editor, takes all the room of a large screen. */
export type SitePage = { path: string; title: string; Page: ComponentType; wide?: true }
/** An entry of a site's menu. count names what waits there: true for all that waits on the site, else a part of it. A part of the site with several pages
 * has tabs, which show on each of them and not on the pages below. Every menu begins with the site's Home by itself. */
export type MenuEntry = { path: string; label: string; icon: LucideIcon; count?: true | keyof Waiting; also?: string[]; tabs?: { path: string; label: string }[] }

/** A page that loads when it is first opened: a site starts with its home alone. */
export const onOpen = <K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) => lazy(() => load().then((m) => ({ default: m[name] })))

const ICON: Record<Site, LucideIcon> = { learn: GraduationCap, arena: Swords, teach: School, org: Building2, forge: Hammer, admin: Wrench }

/** One site: its pages, each in the frame with the site's own menu. home: whether it has a home of its own for this person. */
export function SiteRoutes({ me, site, home = true, menu, pages }: { me: Me; site: Site; home?: boolean; menu: MenuEntry[]; pages: SitePage[] }) {
  return (
    <Routes>
      <Route element={<Frame me={me} site={site} home={home} menu={menu} pages={pages} />}>
        {pages.map((p) => <Route key={p.path} path={p.path} element={<p.Page />} />)}
      </Route>
      <Route path="*" element={<Navigate to={SITES[site].path} replace />} />
    </Routes>
  )
}

/** The page last shown. It outlives a frame, as each site has its own. */
let last: string | undefined

/** The heading that took the focus last. Two pages of one Course have the same one. */
let heading: Element | undefined

/** Another page takes the focus to its heading, so a screen reader says where the person is and Tab goes on from there. A
 * page that puts it somewhere itself, a window that is open, and whatever the person goes to meanwhile keep it. */
function useHeadingFocus(pathname: string) {
  const { state, hash } = useLocation()
  const back = useNavigationType() === "POP"
  const opened = useOpened()
  useEffect(() => {
    const first = last === undefined
    if (last === pathname) return
    last = pathname
    if (first) return
    const at = document.activeElement
    if (at !== heading && at?.closest("[tabindex='-1'], [role=dialog]") || (state as { from?: number } | null)?.from) return
    // It starts at its top. Back and forward go where the browser remembers, and a link to a part of a page goes there.
    if (!back && !hash) window.scrollTo(0, 0)
    ;(document.activeElement as HTMLElement | null)?.blur()
    const go = () => {
      const h1 = document.querySelector<HTMLElement>("main h1")
      const now = document.activeElement
      // Back in a list, the row they had opened. It may come after the heading, or go once the list is read again.
      const row = back && (now === document.body || now === h1) && opened()
      if (row) row.focus()
      if (!h1 || document.activeElement !== document.body) return
      h1.tabIndex = -1
      h1.focus({ preventScroll: true })
      heading = h1
    }
    const over = new AbortController()
    // Its heading comes with the page's code, and another one with its data. A person who acts on the page has found it.
    const seen = new MutationObserver(go)
    seen.observe(document.querySelector("main")!, { childList: true, subtree: true })
    over.signal.addEventListener("abort", () => { seen.disconnect(); clearTimeout(done) })
    const done = setTimeout(() => over.abort(), 5_000)
    for (const act of ["keydown", "pointerdown"]) document.addEventListener(act, () => over.abort(), { capture: true, signal: over.signal })
    go()
    return () => over.abort()
  }, [pathname, state])
}

function Frame({ me, site, home, menu: entries, pages }: { me: Me; site: Site; home: boolean; menu: MenuEntry[]; pages: SitePage[] }) {
  const menu: MenuEntry[] = home ? [{ path: SITES[site].path, label: "Home", icon: House }, ...entries] : entries
  const logout = useLogout()
  // The top bar counts the person's Ranges on every page, and an Admin is told how Ludus is.
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") })
  const usage = status.data?.usage
  const { pathname } = useLocation()
  const [trail, setTrail] = useState<Step[]>([])
  const page = pages.find((p) => matchPath(p.path, pathname))
  const above = menu.find((m) => m.path === trail[0]?.to)
  const entry = above ?? menu.find((m) => [m.path, ...(m.also ?? []), ...(m.tabs ?? []).map((t) => t.path)].some((p) => (p === SITES[site].path ? pathname === p : within(p, pathname)))) ?? (entries.length ? undefined : menu[0])
  const title = trail.at(-1)?.name ?? page?.title
  useEffect(() => { document.title = title ? `${title} - Guildhall` : "Guildhall" }, [title])
  useHeadingFocus(pathname)
  const goBack = useReturn()
  // The Range Lifetime warning shows on every page, for the person's own Ranges.
  const ranges = useLive<Range[]>(["ranges"], "/api/ranges")
  const waiting = useLive<Waiting>(["waiting"], "/api/waiting", { enabled: me.viewAs ? me.viewAs !== "learner" : me.roles.some((r) => r !== "learner") })
  // What is left of the limits follows the Ranges, and the lists of what waits follow their count.
  const qc = useQueryClient()
  useNews(ranges.data, () => qc.invalidateQueries({ queryKey: ["status"] }))
  useNews(waiting.data, () => { for (const k of ["reviews", "forge", "org"]) qc.invalidateQueries({ queryKey: [k], exact: true }) })
  const ending = pathname === "/ranges" || !ranges.isSuccess ? [] : ranges.data?.filter((r) => r.warning) ?? []
  // The most specific of the tabs' addresses that this page is at or below.
  const tab = entry?.tabs?.filter((t) => within(t.path, pathname)).sort((a, b) => b.path.length - a.path.length)[0]
  // A page of the menu or a tab shows the tabs; one below them has the breadcrumb instead, also when what it shows is gone.
  const below = !!entry && !menu.flatMap((m) => [m, ...(m.tabs ?? [])]).some((t) => pages.find((p) => p.path === t.path)?.Page === page?.Page)
  const from = tab && tab.path !== entry?.path ? tab : entry
  const sites = (Object.keys(SITES) as Site[]).filter((s) => mayEnter(me, s))
  const waits = (s: Site) => waitingOn(s, waiting.data, status.data)

  const signOut = <Button variant="plain" size="icon" title="Log out" disabled={logout.busy} onClick={logout.start}><LogOut aria-hidden /><span className="sr-only">Log out</span></Button>

  return (
    <>
      <PlainHTTPBanner />
      <Ready ranges={ranges.data} again={ranges.refetch} />
      <header className="topbar">
        <p className="brand"><b>Guildhall</b></p>
        <nav aria-label="Sites" className="sites">
          {sites.map((s) => {
            const Icon = ICON[s]
            return <Link key={s} to={SITES[s].path} data-site={s} aria-current={s === site ? "true" : undefined}><Icon aria-hidden />{SITES[s].name}<Count n={waits(s)} /></Link>
          })}
        </nav>
        <ViewAs me={me} />
        {usage && <Link to="/ranges" className="hudbar"><span className={`dot ${usage.rangesUsed ? "" : "off"}`} aria-hidden /><span>Ranges <b>{usage.rangesUsed}{!!usage.rangeLimit && ` of ${usage.rangeLimit}`}</b></span></Link>}
        {/* On a phone the person is up here, and the menu at the bottom of the screen. */}
        <div className="me">
          <Link to="/profile"><Avatar email={me.email} avatar={me.avatar} size={32} /><span className="sr-only">Your Profile</span></Link>
          {signOut}
        </div>
      </header>
      <div className="shell">
        <aside className="menu" aria-label={SITES[site].name}>
          <p className="site-name">{SITES[site].name}</p>
          <nav aria-label="Main" className="nav">
            {menu.map((m) => (
              <Link key={m.path} to={m.path} aria-current={m === entry ? "page" : undefined}>
                <m.icon aria-hidden />{m.label}{m.count && <Count n={m.count === true ? waits(site) : waiting.data?.[m.count] ?? 0} />}
              </Link>
            ))}
          </nav>
          <div className="me">
            <Link to="/profile">
              <Avatar email={me.email} avatar={me.avatar} size={34} />
              <span className="min-w-0"><b className="block truncate" title={me.email}>{nameOf(me.email)}</b><span className="who">{roleOfMe(me)} · Level {levelProgress(me.xp).level}</span></span>
            </Link>
            {signOut}
          </div>
        </aside>
        {logout.asks}
        <main className={page?.wide && "wide"}>
          {below && from && (
            <nav aria-label="Breadcrumb" className="crumbs">
              <ArrowLeft aria-hidden />
              {[...(above ? [] : [{ name: from === menu[0] ? SITES[site].name : from.label, to: from.path }]), ...trail.slice(0, -1)].map((s: Step, i) => (
                <span key={i}>{i > 0 && " / "}{s.to ? <Link to={s.to} state={s.state} onClick={(e) => goBack(e, s.to!)}>{s.name}</Link> : s.name}</span>
              ))}
            </nav>
          )}
          <LoginEnded />
          {(site === "learn" || site === "arena") && pathname !== "/" && !within("/simulations", pathname) && !location.search.includes("simulation=") && !within("/learning", pathname) && <SimulationNotice />}
          {me.isAdmin && status.data?.ludusProblem && pathname !== "/admin/ludus" && (
            <Note tone="warn" role="status" className="mb-4">
              <b>No Range can launch.</b> {status.data.ludusProblem[0].toUpperCase() + status.data.ludusProblem.slice(1)}.{" "}
              <Link to="/admin/ludus" className="font-semibold underline">Open Ludus</Link>
            </Note>
          )}
          {ending.length > 0 && (
            <div role="alert" className="mb-4"><Note tone="warn">
              {ending.map(r => <Expiring key={r.id} range={r} extend={mayExtend(r, usage)} />)}
            </Note></div>
          )}
          {!below && entry?.tabs && (
            <nav aria-label={entry.label} className="mb-4 flex flex-wrap gap-1.5">
              {entry.tabs.map((t) => <Link key={t.path} to={t.path} className="chip" aria-current={t === tab ? "page" : undefined}>{t.label}</Link>)}
            </nav>
          )}
          <Trail value={setTrail}><Suspense fallback={<Loading what="the page" />}><Outlet /></Suspense></Trail>
        </main>
      </div>
    </>
  )
}

/** Says that the login ran out while the page is open. The page stays, as it may hold what someone typed; one press leads to
 * the sign-in and back here. Any other failure to read who this is says nothing about the login. */
function LoginEnded() {
  useLocation() // the way back is of the page that shows
  const here = () => loginPath(location.pathname + location.search + location.hash)
  const { error } = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") })
  if (!(error instanceof ApiError && error.status === 401)) return null
  return (
    <div role="alert" className="sticky top-[calc(var(--top)+0.5rem)] z-20 mb-4"><Note tone="warn">
      <b>Your login ran out.</b> Nothing more is read or saved until you sign in again.{" "}
      {/* Read again as it is pressed: the address is ahead of the page while the next one loads. */}
      <a href={here()} onClick={(e) => { e.currentTarget.href = here() }} className="font-semibold underline">Sign in again</a>
    </Note></div>
  )
}

/** How much waits for the person. */
const Count = ({ n }: { n: number }) => n > 0 && <span className="count">{n}<span className="sr-only"> waiting</span></span>
