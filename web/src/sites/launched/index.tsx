import { useMutation, useQueryClient } from "@tanstack/react-query"
import { ArrowLeft, LogOut } from "lucide-react"
import { lazy, Suspense, useEffect, useRef, useState } from "react"
import { Navigate, Route, Routes, useParams } from "react-router"
import { api } from "@/api/client"
import type { LMSSession } from "@/api/types"
import { Button, Loading, Note, PlainHTTPBanner, ReadError } from "@/components/ui"
import { SystemPage } from "@/shared/Form"
import { RangeUnit, useLearnCourse } from "@/shared/RangeUnit"
import { ConfirmWindow } from "@/components/Window"
import { Ready } from "@/shared/Ready"
import { useTrail } from "@/shared/trail"
import { unitOf } from "@/start/Launch"
import { useLive } from "@/shared/live"

const Console = lazy(() => import("@/shared/console/Console").then((m) => ({ default: m.Console })))

/** All that someone whom another LMS launched sees of Guildhall: their Range Unit, its Range's console, and the way back. */
export function LaunchedRoutes() {
  const qc = useQueryClient()
  const launch = useLive<LMSSession>(["launched"], "/api/launched")
  const leave = useMutation({ mutationFn: () => api<LMSSession>("/api/launched/leave", {}), onSuccess: (s) => qc.setQueryData(["launched"], s) })
  const s = launch.data
  // Whoever asked to finish here goes back by themselves, once the end is there and only to an address of their LMS.
  const leaving = useRef(false)
  if (s?.state === "ending") leaving.current = true
  useEffect(() => { if (leaving.current && s?.state === "ended" && s.returnUrl && s.returnKnown) window.location.assign(s.returnUrl) }, [s])
  if (!s) {
    return <main className="p-8">{launch.isError ? <ReadError what="Your launch" error={launch.error} onRetry={() => launch.refetch()} retrying={launch.isFetching} /> : <Loading what="your Range Unit" />}</main>
  }
  if (s.state === "ended") return <Ended s={s} />
  return (
    <Routes>
      <Route path="/console/:id" element={<Suspense><Console launched={s} /></Suspense>} />
      <Route path="/courses/:slug/:unit" element={<Unit s={s} busy={leave.isPending} error={leave.error} onLeave={() => { leaving.current = true; leave.mutate() }} />} />
      <Route path="*" element={<Navigate to={unitOf(s)} replace />} />
    </Routes>
  )
}

function Unit({ s, busy, error, onLeave }: { s: LMSSession; busy: boolean; error: Error | null; onLeave: () => void }) {
  const [asking, setAsking] = useState(false)
  const normal = s.mode === "Normal"
  const ending = s.state === "ending"
  return (
    <>
      <PlainHTTPBanner />
      <header className="flex flex-wrap items-center gap-3 border-b bg-panel px-4 py-2">
        <p className="min-w-0 flex-1 [overflow-wrap:anywhere]">Opened from <b>{s.lms}</b></p>
        <Button variant="normal" size="sm" disabled={busy || ending} onClick={() => (normal ? setAsking(true) : onLeave())}><LogOut aria-hidden /> Finish and return</Button>
      </header>
      <main className="mx-auto max-w-[1760px] p-4 sm:p-6">
        {ending && <Note tone="info" role="status" className="mb-4">Your last Submit is being graded. {s.lms} gets the result, and you go back, when that is done.</Note>}
        {!normal && <Note tone="info" className="mb-4">{s.lms} opened this to look at only: there is no Range, and nothing is graded or recorded.</Note>}
        {s.stopped && <Note tone="warn" className="mb-4">{s.lms} does not take what Guildhall reports. Guildhall keeps your results: open this Range Unit from {s.lms} again to report a pass.</Note>}
        {error && !asking && <Note tone="bad" role="alert" className="mb-4">{error.message}</Note>}
        <TheirUnit s={s} />
      </main>
      {asking && (
        <ConfirmWindow title="Finish and return?" action={busy ? "Finishing..." : "Finish and return"} tone="primary" busy={busy} onConfirm={onLeave} onCancel={() => setAsking(false)}
          extra={error && <Note tone="bad" role="alert" className="mt-3">{error.message}</Note>}>
          <p>{s.lms} gets a pass as soon as you have one. Without one, it now gets your best Submit as not passed. To try again after this, open the Range Unit from {s.lms} again.</p>
          <p className="mt-2">Your Range stays as it is. Destroy it first if you are done with it.</p>
        </ConfirmWindow>
      )}
    </>
  )
}

/** The Range Unit their launch is for, without the Course around it. */
function TheirUnit({ s }: { s: LMSSession }) {
  const { slug = "", unit = "" } = useParams()
  const course = useLearnCourse(slug)
  const c = course.data
  const u = c?.units.find((x) => x.kind === "range" && x.key === unit)
  useTrail(u?.title)
  if (!c) return course.isError ? <ReadError what="Your Range Unit" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} /> : <Loading what="your Range Unit" />
  return u ? <><Ready ranges={u.range && [u.range]} again={course.refetch} /><RangeUnit course={{ ...course, data: c }} u={u} launched={s} /></> : <Note tone="bad" role="alert">This Course has no Range Unit {unit}.</Note>
}

/** The launch is over: how its report went, and the way back. */
export function Ended({ s }: { s: LMSSession }) {
  return (
    <SystemPage title="This launch has ended">
      <p role="status" className="text-small text-muted">
        {s.stopped ? `${s.lms} did not take what Guildhall reported. Guildhall keeps your results, and its Admins see this. To report a pass, open the Range Unit from ${s.lms} again.`
          : s.waiting > 0 ? `Guildhall is telling ${s.lms} how it went. It goes on by itself, so you can leave.`
          : `${s.lms} has been told how it went. To go on, open the Range Unit from there again.`}
      </p>
      {s.returnUrl && (
        <>
          {!s.returnKnown && <Note tone="warn" className="mt-3">The way back leads to <b>{s.returnHost}</b>, which is not the address the Admins here know {s.lms} by.</Note>}
          <Button asChild className="mt-5 h-11 w-full"><a href={s.returnUrl} rel="noreferrer"><ArrowLeft aria-hidden /> Back to {s.returnKnown ? s.lms : s.returnHost}</a></Button>
        </>
      )}
      {!s.returnUrl && <p className="mt-3 text-small">You can close this tab.</p>}
    </SystemPage>
  )
}
