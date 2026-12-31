import { ChevronLeft, ChevronRight, Eye } from "lucide-react"
import { type KeyboardEvent as Key, type PointerEvent as Pointer, useCallback, useEffect, useRef, useState } from "react"
import { useParams } from "react-router"
import { ApiError } from "@/api/client"
import type { LMSSession, Range } from "@/api/types"
import { PlainHTTPBanner } from "@/components/ui"
import { kept, keep } from "@/lib/kept"
import { unitHref } from "@/lib/course"
import { useLearnCourse } from "@/shared/RangeUnit"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { Panel } from "./Panel"
import { useShare, whoIsThere } from "./share"
import { Away, Basic, useScreen } from "./useScreen"

/** The Workstation's screen over the whole window, in its own tab, with a panel that folds out beside it: the lesson, its
 * Checks and what acts on the machine. launched: another LMS opened the Range Unit, and there is no Range page then. */
export function Console({ launched }: { launched?: LMSSession }) {
  const id = Number(useParams().id)
  const access = useLive<Range>(["range", String(id)], `/api/ranges/${id}`, { enabled: !launched })
  if (!launched && access.error instanceof ApiError && [401, 403, 404].includes(access.error.status ?? 0)) {
    return <main className="panel m-4 grid gap-4"><h1>Workstation access closed</h1>
      <p>This Range is no longer available to this session.</p><a className="underline" href="/ranges">Open Ranges</a></main>
  }
  return <Session key={id} id={id} launched={launched} range={access.data} />
}

function Session({ id, launched, range }: { id: number; launched?: LMSSession; range?: Range }) {
  const me = useMe()
  const slug = range?.simulation ? "" : launched?.slug ?? range?.course ?? ""
  // Somebody else's Range is there to be looked at. The lesson and its Checks beside it would be the viewer's own.
  const theirs = !!range && !!me && range.owner !== me.email
  const course = useLearnCourse(slug, !!slug && !theirs)
  const u = course.data?.units.find((x) => x.key === (launched?.unit ?? range?.unit))
  const r = range ?? (u?.range?.id === id ? u.range : undefined)
  const lesson = !course.isError && course.data && u?.range?.id === id ? { course: { ...course, data: course.data }, u } : undefined
  const simulation = !theirs && range?.simulationId
  const back = simulation ? { to: "/simulations/"+simulation, name: "Simulation" } : lesson ? { to: launched ? `/courses/${encodeURIComponent(launched.slug)}/${encodeURIComponent(launched.unit)}` : unitHref(lesson.course.data, lesson.u), name: "Range Unit" }
    : { to: theirs ? `/admin/ludus/ranges?range=${id}` : `/ranges?range=${id}`, name: "Ranges" }
  const name = r?.blueprint ?? "Workstation"
  useEffect(() => { document.title = `${name} - Guildhall` }, [name])

  const { place, screen, state, why, basic, copied, again } = useScreen(`/api/ranges/${id}`)
  const who = useShare(id, screen, state === "open" && !!simulation)

  // Beside a lesson the panel is there from the start. What the person did with it last holds from then on.
  const [folded, setFolded] = useState(() => kept("console-folded"))
  const open = folded === undefined ? !!lesson || !!simulation : folded !== "yes"
  const [wide, setWide] = useState(() => Number(kept("console-width")) || 26)
  const panel = useRef<HTMLElement>(null)
  const show = useCallback((is: boolean) => { setFolded(is ? "no" : "yes"); keep("console-folded", is ? "no" : "yes") }, [])
  const toScreen = useCallback(() => screen.current?.focus(), [screen])
  // Ctrl+Alt+Shift, let go of without another key, goes between the machine and the panel.
  useEffect(() => {
    let alone = false
    const down = (e: KeyboardEvent) => { alone = e.ctrlKey && e.altKey && e.shiftKey && ["Control", "Alt", "Shift", "Meta"].includes(e.key) }
    const up = () => {
      if (!alone) return
      alone = false
      screen.current?.release()
      if (panel.current?.contains(document.activeElement)) toScreen()
      else { show(true); setTimeout(() => panel.current?.focus()) }
    }
    addEventListener("keydown", down, true)
    addEventListener("keyup", up, true)
    return () => { removeEventListener("keydown", down, true); removeEventListener("keyup", up, true) }
  }, [screen, show, toScreen])

  const rem = () => parseFloat(getComputedStyle(document.documentElement).fontSize)
  const widest = () => Math.max(20, innerWidth / rem() - 22) // the machine keeps its part, as --wide has it too
  const resize = (to: number) => { const w = Math.round(Math.min(Math.max(to, 20), widest()) * 10) / 10; setWide(w); keep("console-width", String(w)) }
  const drag = (e: Pointer<HTMLDivElement>) => { if (e.currentTarget.hasPointerCapture(e.pointerId)) resize((innerWidth - e.clientX) / rem()) }
  const nudge = (e: Key) => { const by = e.key === "ArrowLeft" ? 1 : e.key === "ArrowRight" ? -1 : 0; if (by) { e.preventDefault(); resize(Math.min(wide, widest()) + by) } }

  return (
    <div className="console" data-open={open || undefined} style={{ "--wide": `min(${wide}rem, max(20rem, 100vw - 22rem))` } as React.CSSProperties}>
      <h1 className="sr-only">{name}, Workstation</h1>
      <PlainHTTPBanner />
      <div className="console-body">
        <main className="console-screen">
          <div ref={place} className="absolute inset-0" role="region" aria-label="Workstation screen" onBlur={() => screen.current?.release()} />
          {state !== "open" && <Away over={state === "over"} why={why} onAgain={again} />}
          <div className="console-top">
            {who.length > 0 && <p role="status" className="console-who"><Eye aria-hidden /> {whoIsThere(who)}</p>}
            {state === "open" && basic && <Basic why={basic} onAgain={again} />}
          </div>
        </main>
        <button type="button" className="console-handle" aria-expanded={open} aria-controls="console-panel" onClick={() => { show(!open); if (open) toScreen() }}>
          {open ? <ChevronRight aria-hidden /> : <ChevronLeft aria-hidden />}<span className="sr-only">Panel</span>
        </button>
        <aside ref={panel} id="console-panel" tabIndex={-1} hidden={!open} aria-label="Panel" className="console-panel">
          <div role="separator" tabIndex={0} aria-orientation="vertical" aria-label="Width of the panel" aria-valuenow={Math.round(Math.min(wide, widest()))} aria-valuemin={20} aria-valuemax={Math.round(widest())} className="console-edge"
            onPointerDown={(e) => { e.preventDefault(); e.currentTarget.setPointerCapture(e.pointerId) }} onPointerMove={drag} onKeyDown={nudge} />
          <Panel unread={course.isError && !course.data ? course : undefined} {...{ id, r, theirs, lesson, launched, back, screen, state, copied }} basic={!!basic} onAgain={again} />
        </aside>
      </div>
    </div>
  )
}
