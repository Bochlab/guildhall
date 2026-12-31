import { ChevronLeft, ChevronRight, Eye, RotateCw, X } from "lucide-react"
import { type KeyboardEvent as Key, type PointerEvent as Pointer, useCallback, useEffect, useRef, useState } from "react"
import { useParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Console as VncTicket, Desktop, LMSSession, Range } from "@/api/types"
import { Button, PlainHTTPBanner } from "@/components/ui"
import { kept, keep } from "@/lib/kept"
import { unitHref } from "@/lib/course"
import { useLearnCourse } from "@/shared/RangeUnit"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { Panel } from "./Panel"
import type { Screen } from "./screen"
import { useShare, whoIsThere } from "./share"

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
          {state === "open" && basic && <Basic why={basic} onAgain={again} />}
          {who.length > 0 && <p role="status" className="console-who"><Eye aria-hidden /> {whoIsThere(who)}</p>}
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

export type State = "opening" | "open" | "over"

/** Opens the Workstation's screen: its remote desktop, or while that does not answer the VM's own screen. from: the address
 * of the Range for whoever opens it. */
export function useScreen(from: string) {
  const place = useRef<HTMLDivElement>(null)
  const screen = useRef<Screen>(null)
  const [state, setState] = useState<State>("opening")
  const [why, setWhy] = useState("")
  const [basic, setBasic] = useState("") // why it is the VM's own screen
  const [copied, setCopied] = useState("")
  const [attempt, setAttempt] = useState(0) // a way in works once, so opening it again asks for a new one
  useEffect(() => {
    let gone = false, mine: Screen | undefined
    const at = document.createElement("div")
    at.className = "absolute inset-0"
    place.current!.replaceChildren(at)
    setState("opening"); setWhy(""); setBasic(""); setCopied("")
    const heard = {
      open: () => { if (!gone) { setState("open"); setTimeout(() => { if (document.activeElement === document.body) mine?.focus() }) } },
      over: (says?: string) => { if (!gone) { setState("over"); setWhy(says ?? "") } },
      copied: (text: string) => { if (!gone) setCopied(text) },
    }
    const opened = (s: Screen) => { if (gone) s.close(); else { mine = s; screen.current = s } }
    void (async () => {
      try {
        const [to, { openDesktop }] = await Promise.all([api<Desktop>(`${from}/desktop`, {}), import("./desktop")])
        if (gone) return
        opened(await openDesktop(at, to, heard))
        return
      } catch (e) {
        if (gone) return
        console.info("no remote desktop", e instanceof Error ? e.message : (e as { backtrace?: () => string }).backtrace?.() ?? e)
      }
      at.replaceChildren()
      try {
        const [to, { openVnc }] = await Promise.all([api<VncTicket>(`${from}/console`, {}), import("./vnc")])
        if (gone) return
        setBasic("The machine's remote desktop does not answer, so this is its plain screen. It has a fixed size. Instead of a clipboard, Type for me in the panel types what you paste there.")
        opened(openVnc(at, to, heard))
      } catch (e) { heard.over((e as Error).message) }
    })()
    return () => { gone = true; screen.current = null; mine?.close() }
  }, [from, attempt])
  return { place, screen, state, why, basic, copied, again: useCallback(() => setAttempt((n) => n + 1), []) }
}

export function Away({ over, why, onAgain }: { over: boolean; why: string; onAgain: () => void }) {
  return (
    <div className="absolute inset-0 grid place-items-center bg-art p-4" role="status">
      {over ? (
        <section className="window w-full max-w-sm text-center" aria-labelledby="over-title">
          <div className="p-5">
            <img src="/art/no-signal.png" alt="" aria-hidden className="pixelated mx-auto mb-2 size-24" onError={(e) => { e.currentTarget.style.display = "none" }} />
            <h2 id="over-title" className="name mb-1">No signal</h2>
            <p className="mb-4 text-small text-muted">{why || "The machine closed the connection. Signing out there or a restart does that."}</p>
            <Button variant="normal" onClick={onAgain}><RotateCw aria-hidden /> Reconnect</Button>
          </div>
        </section>
      ) : <p className="flex items-center gap-2 text-ui text-muted"><span className="dot warn animate-pulse" aria-hidden />Connecting to the machine...</p>}
    </div>
  )
}

export function Basic({ why, onAgain }: { why: string; onAgain: () => void }) {
  const [read, setRead] = useState(false)
  if (read) return null
  return (
    <div role="status" className="window absolute inset-x-3 top-3 z-10 mx-auto flex max-w-xl flex-wrap items-center gap-2 px-3 py-2 text-small">
      <p className="min-w-0 flex-1 basis-60">{why}</p>
      <Button size="sm" variant="normal" onClick={onAgain}><RotateCw aria-hidden /> Try again</Button>
      <Button size="icon-sm" variant="plain" onClick={() => setRead(true)}><X aria-hidden /><span className="sr-only">Close</span></Button>
    </div>
  )
}
