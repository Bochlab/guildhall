import { useQuery, useQueryClient } from "@tanstack/react-query"
import { type ComponentType, lazy, Suspense, useEffect, useRef } from "react"
import { Link, Navigate, Route, Routes, useLocation } from "react-router"
import { api } from "@/api/client"
import type { Me, Named, SetupStatus } from "@/api/types"
import { Button, Note, PlainHTTPBanner } from "@/components/ui"
import { setNames } from "@/lib/names"
import { loginPath, returnTo, wasLaunched } from "@/lib/signin"
import { mayEnter, ROLE, type Site, siteOf, SITES } from "@/lib/sites"
import { dropUnsaved } from "@/lib/unsaved"
import { SystemPage } from "@/shared/Form"
import { SwitchTo } from "@/shared/ViewAs"

// Each site is loaded only by someone on it who may enter it, and the login page loads none.
const SITE: Record<Site, ComponentType<{ me: Me }>> = {
  learn: lazy(() => import("@/sites/learn")),
  arena: lazy(() => import("@/sites/arena")),
  teach: lazy(() => import("@/sites/teach")),
  org: lazy(() => import("@/sites/org")),
  forge: lazy(() => import("@/sites/forge")),
  admin: lazy(() => import("@/sites/admin")),
}
// Whoever is signed in has no need of the login page.
const Login = lazy(() => import("@/start/Login").then((m) => ({ default: m.Login })))
const Setup = lazy(() => import("@/start/Setup").then((m) => ({ default: m.Setup })))
const SetupLudus = lazy(() => import("@/start/Setup").then((m) => ({ default: m.SetupLudus })))
const SetupCourses = lazy(() => import("@/start/Setup").then((m) => ({ default: m.SetupCourses })))
const Invite = lazy(() => import("@/start/Invite").then((m) => ({ default: m.Invite })))
const Launched = lazy(() => import("@/sites/launched").then((m) => ({ default: m.LaunchedRoutes })))
const Reset = lazy(() => import("@/start/Invite").then((m) => ({ default: m.Reset })))
// Only who another LMS sends is launched.
const LaunchPage = lazy(() => import("@/start/Launch").then((m) => ({ default: m.LaunchPage })))
const LaunchOver = lazy(() => import("@/start/Launch").then((m) => ({ default: m.LaunchOver })))
// Only a console tab loads what draws a machine's screen.
const WatchSeat = lazy(() => import("@/sites/teach/WatchSeat").then((m) => ({ default: m.WatchSeat })))
const Console = lazy(() => import("@/shared/console/Console").then((m) => ({ default: m.Console })))

export function App() {
  // While Guildhall does not answer it is asked again, so that an open page goes on by itself.
  const setup = useQuery({ queryKey: ["setup"], queryFn: () => api<SetupStatus>("/api/setup"), refetchInterval: (q) => q.state.status === "error" && 5_000 })
  // What could not be read meanwhile is read again.
  const qc = useQueryClient()
  const away = setup.isError
  useEffect(() => { if (away) return () => { void qc.refetchQueries({ type: "active", predicate: (q) => q.state.status === "error" && q.queryKey[0] !== "setup" }) } }, [away, qc])
  // A 401 means nobody is logged in; react-query keeps it as an error and data stays undefined.
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me"), enabled: setup.data?.needed === false })
  // Someone else signed in: the work the last person left in this tab is not for them.
  const email = me.data?.email
  const who = me.data && `${email} as ${me.data.viewAs}`
  const last = useRef(who)
  useEffect(() => {
    if (!email) return
    dropUnsaved(email)
    // Also when that was in another tab, or a switch of role there: the page begins anew, so nothing read or typed before
    // is in its memory.
    if (last.current && last.current !== who) window.location.reload()
    last.current = who
  }, [email, who])

  // What people are called, before a page names one. Without it they go by their emails.
  const names = useQuery({ queryKey: ["names"], queryFn: async () => { const list = await api<Named[]>("/api/names"); setNames(list); return list }, enabled: !!me.data && !me.data.launched,
    notifyOnChangeProps: ["data", "isFetched"] }) // a new name is drawn when it comes, on every page

  // Only until the first answer: signed out, a later read has no data again, and a page taken away for it would lose what
  // was typed and what a refusal said.
  if (setup.isPending || (setup.data?.needed === false && !me.isFetched)) return null
  if (!setup.data) return <main className="p-8"><Note tone="bad" role="alert"><b>Guildhall does not answer.</b> This page is connecting again and opens by itself.</Note></main>

  return (
    <>
      {/* The page stays as it is: it may hold what someone typed. */}
      <div aria-live="polite" className="fixed inset-x-3 top-3 z-50 mx-auto w-fit max-w-xl">
        {setup.isError && <Note tone="warn"><b>Guildhall does not answer.</b> This page is connecting again and keeps what you typed.</Note>}
      </div>
      {/* Signed in, the frame and the console show it themselves. */}
      {!me.data && <PlainHTTPBanner />}
      <Suspense>{setup.data.needed ? <SetupRoutes /> : me.data ? (me.data.launched || names.isFetched) && <SignedIn me={me.data} /> : <LoginRoutes />}</Suspense>
    </>
  )
}

function SetupRoutes() {
  return (
    <Routes>
      <Route path="/setup/*" element={<Setup />} />
      <Route path="*" element={<Navigate to="/setup" replace />} />
    </Routes>
  )
}

function SignedIn({ me }: { me: Me }) {
  const { pathname, search } = useLocation()
  if (pathname.startsWith("/launch/")) return <LaunchRoutes />
  if (pathname === "/reset") return <Reset />
  if (me.launched) return <Launched />
  if (pathname === "/setup/ludus" && me.isAdmin) return <SetupLudus />
  if (pathname === "/setup/courses" && me.isAdmin) return <SetupCourses />
  // Just signed in: back to the page asked for while signed out, else Learn's home. Marked restored: a page that would
  // start something on its own (an activity's launch) waits for a click.
  if (pathname === "/login") return <Navigate to={returnTo(new URLSearchParams(search).get("next")) ?? "/"} replace state={{ restored: true }} />
  if (pathname.startsWith("/console/")) return <Routes><Route path="/console/:id" element={<Console />} /><Route path="/console/simulations/:sim/ranges/:range" element={<WatchSeat />} /></Routes>
  const site = siteOf(pathname)
  if (!mayEnter(me, site)) return <NoAccess me={me} site={site} />
  const Pages = SITE[site]
  return <Pages me={me} />
}

/** A site the person may not enter: nothing of it is loaded, and the server refuses what is behind it. Whoever has the role
 * and works in another may switch to it. */
function NoAccess({ me, site }: { me: Me; site: Site }) {
  const { name } = SITES[site]
  const role = site === "org" && !me.roles.includes("owner") && me.roles.includes("trainer") ? "trainer" : SITES[site].role // both work there
  return (
    <SystemPage title={`You cannot open ${name}`}>
      <p className="text-small text-muted">
        {me.roles.includes(role) ? `The ${ROLE[role]} role opens it, and you work as ${ROLE[me.viewAs]} now.` : site === "org" ? "It opens for whoever belongs to an Organization." : `An Admin can give you the ${ROLE[role]} role.`}
      </p>
      <SwitchTo me={me} role={role} className="mt-5 [&>.btn]:h-11 [&>.btn]:w-full" />
      <Button asChild variant={me.roles.includes(role) ? "plain" : "primary"} className="mt-5 h-11 w-full"><Link to="/">Go to Learn</Link></Button>
    </SystemPage>
  )
}

/** Where another LMS sends its learners, whoever is signed in. */
const LaunchRoutes = () => <Routes><Route path="/launch/:release/:unit" element={<LaunchPage />} /></Routes>

function LoginRoutes() {
  // Signed out on a page (a link, a lost sign-in), the login page names it, and signing in comes back to it.
  const { pathname, search, hash } = useLocation()
  if (pathname.startsWith("/launch/")) return <LaunchRoutes />
  if (wasLaunched() && /^\/(courses|console)\//.test(pathname)) return <LaunchOver />
  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      <Route path="/invite" element={<Invite />} />
      <Route path="/reset" element={<Reset />} />
      <Route path="*" element={<Navigate to={loginPath(pathname + search + hash)} replace />} />
    </Routes>
  )
}
