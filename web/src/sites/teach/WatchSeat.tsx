import { ArrowLeft, Command, Hand, Keyboard, Maximize, Minimize, MonitorUp } from "lucide-react"
import { type KeyboardEvent, type MouseEvent, type PointerEvent, type WheelEvent, useCallback, useEffect, useRef, useState } from "react"
import { useParams } from "react-router"
import { ApiError } from "@/api/client"
import type { Simulation } from "@/api/types"
import { Badge, Button, PlainHTTPBanner } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { Away, Basic, useScreen } from "@/shared/console/useScreen"
import { placeOn } from "@/shared/console/input"
import { Tool, Tools } from "@/shared/console/Panel"
import { press, useWatch, type Watch } from "@/shared/console/watch"
import { useLive } from "@/shared/live"
import { MachineList, noPicture, useMachines } from "./SeatScreen"
import { base, directory } from "./SimulationList"
import { who } from "./SimulationSeats"

/** A participant's Workstation over the whole window, for whoever runs the Simulation: they watch it, help on it, or connect
 * to it themselves while the participant is not there. */
export function WatchSeat() {
  const { sim, range } = useParams()
  const run = useLive<Simulation[]>(["simulation-seat", sim], `${base}/${sim}`), it = run.data?.[0]
  const seat = it?.seats.find((s) => s.rangeId === Number(range)), over = it?.state === "ended"
  const name = seat ? who(seat) : "The participant"
  useEffect(() => { document.title = `${name} - Guildhall` }, [name])
  // Over, it neither goes on asking for a screen nor shows the machines as they were.
  if (over || (run.isSuccess && !seat) || (run.error instanceof ApiError && [401, 403, 404].includes(run.error.status ?? 0)))
    return <main className="panel m-4 grid gap-4"><h1>{over ? "This Simulation has ended" : "This Range is not here"}</h1>
      <p>{over ? "Its screens closed with it, and the Ranges are being removed." : "It is gone, or you do not run this Simulation."}</p>
      <a className="underline" href={over ? `${directory}?id=${sim}` : directory}>{over ? "Open its results" : "Open Simulations"}</a></main>
  return <Seat key={range} name={name} title={it?.name} run={`${directory}?id=${sim}`} at={`${base}/${sim}/ranges/${range}`} />
}

/** at: the address of their Range. run: the page of the Simulation, and title its name. */
function Seat({ name, title, run, at }: { name: string; title?: string; run: string; at: string }) {
  const watch = useWatch(at), { now } = watch, machines = useMachines(at)
  const [asking, setAsking] = useState(false), [remote, setRemote] = useState(false)
  // The participant came: the machine shows its desktop to them, and to whoever watches as a picture.
  useEffect(() => { if (now?.on) { setRemote(false); setAsking(false) } }, [now?.on])

  const mine = !!now?.mine
  return (
    <div className="console" data-open style={{ "--wide": "min(24rem, 100vw)" } as React.CSSProperties}>
      <h1 className="sr-only">Workstation of {name}</h1>
      <PlainHTTPBanner />
      <div className="console-body max-[860px]:flex-col">
        {remote ? <Remote at={at} /> : <Watched watch={watch} name={name} />}
        <aside aria-label="Panel" className="console-panel watch-panel">
          <header className="grid gap-2.5 border-b bg-panel p-3">
            <div className="flex items-start gap-2.5">
              <div className="min-w-0 flex-1">
                <h2 className="name [overflow-wrap:anywhere]">{name}</h2>
                <p className="text-small text-muted">{title}</p>
              </div>
              <Button asChild size="sm" variant="plain" className="flex-none"><a href={run}><ArrowLeft aria-hidden /> Simulation</a></Button>
            </div>
            <div className="flex flex-wrap items-center gap-2" role="status">
              <Badge tone={remote ? "warn" : now?.on ? (mine ? "warn" : "ok") : "dim"}>{remote ? "You are connected" : !now ? "Connecting" : !now.on ? "Not there" : mine ? "You help" : "You watch"}</Badge>
              {now?.helper && !mine && <span className="text-small text-gold">{now.helper} helps.</span>}
            </div>
            {!remote && now?.on && (mine
              ? <Button variant="primary" onClick={() => watch.control(false)}><Hand aria-hidden /> Stop helping</Button>
              : <Button variant="primary" disabled={!!now.helper || !watch.seen} onClick={() => { watch.control(true); watch.canvas.current?.focus() }}><Hand aria-hidden /> Take control</Button>)}
            {!remote && mine && <Keys act={watch.act} focus={() => watch.canvas.current?.focus()} />}
            {!remote && now && !now.on && <Button variant="primary" onClick={() => setAsking(true)}><MonitorUp aria-hidden /> Connect to it</Button>}
            {remote && <Button variant="normal" onClick={() => setRemote(false)}>Leave the machine</Button>}
          </header>
          <div className="grid min-h-0 flex-1 content-start gap-3 overflow-y-auto p-4">
            <p className="text-small text-muted">{remote ? `${name} reads that you are connected.` : mine ? `Your keyboard and pointer go to ${name}'s screen while it has the focus. Theirs work too, and they read that you help.` : !now ? "No picture is kept." : now.shown ? `${name} reads that you watch. No picture is kept.` : `${name} is not told that you watch, only when you help or connect. No picture is kept.`}</p>
            {!!now?.others?.length && <p className="text-small">Also here: {now.others.map((o) => o.name).join(", ")}</p>}
            <h3 className="part">Machines</h3>
            <MachineList query={machines} />
          </div>
        </aside>
      </div>
      {asking && (
        <ConfirmWindow title={`Connect to ${name}'s Workstation?`} action="Connect" tone="primary" onConfirm={() => { setAsking(false); setRemote(true) }} onCancel={() => setAsking(false)}>
          <p>You sign in with the login the Workstation has. If {name} uses it through a remote desktop program of their own, that is disconnected. They read that you are connected.</p>
        </ConfirmWindow>
      )}
    </div>
  )
}

/** The machine itself, as its participant would have it. */
function Remote({ at }: { at: string }) {
  const { place, screen, state, why, basic, again } = useScreen(at)
  return (
    <main className="console-screen grid grid-rows-[minmax(0,1fr)_auto]">
      <div className="relative">
        <div ref={place} className="absolute inset-0" role="region" aria-label="Workstation screen" onBlur={() => screen.current?.release()} />
        {state !== "open" && <Away over={state === "over"} why={why} onAgain={again} />}
        <div className="console-top">{state === "open" && basic && <Basic why={basic} onAgain={again} />}</div>
      </div>
      <div className="border-t bg-panel p-2"><Tools {...{ screen, on: state === "open", onAgain: again }} /></div>
    </main>
  )
}

const MOVE = 40 // milliseconds between two places of the pointer

/** The participant's screen as a picture. Whoever helps has their keyboard and pointer on it. */
function Watched({ watch, name }: { watch: Watch; name: string }) {
  const { canvas, now, act } = watch, mine = !!now?.mine, why = noPicture(watch, name)
  const held = useRef(new Set<string>()), moved = useRef(0), last = useRef({ x: 0, y: 0 })
  const letGo = useCallback(() => { for (const code of held.current) act({ do: "keyup", code }); held.current.clear() }, [act])
  const spot = (e: { clientX: number; clientY: number }) => {
    const c = canvas.current!
    return placeOn(c.getBoundingClientRect(), c.width, c.height, e.clientX, e.clientY)
  }
  const at = (e: { clientX: number; clientY: number }) => (last.current = spot(e) ?? last.current) // let go beside the picture, a button is let go at its edge
  const move = (e: PointerEvent) => {
    if (!mine || e.timeStamp - moved.current < MOVE || !spot(e)) return
    moved.current = e.timeStamp
    act({ do: "move", ...at(e) })
  }
  const button = (what: "down" | "up") => (e: MouseEvent) => { if (mine && (what === "up" || spot(e))) act({ do: what, ...at(e), button: e.button }) }
  const key = (e: KeyboardEvent) => {
    if (!mine) return
    e.preventDefault()
    if (e.type === "keydown") held.current.add(e.code)
    else held.current.delete(e.code)
    act({ do: e.type === "keydown" ? "key" : "keyup", code: e.code, key: e.key })
  }
  const wheel = (e: WheelEvent) => { if (mine && spot(e)) act({ do: "wheel", ...at(e), by: e.deltaMode ? e.deltaY * 20 : e.deltaY }) }
  return (
    <main className="console-screen">
      <canvas ref={canvas} hidden={!!why} tabIndex={mine ? 0 : -1} role={mine ? "application" : "img"} aria-label={`Screen of ${name}`} className="watched absolute inset-0" data-mine={mine || undefined}
        onPointerDown={(e) => { if (mine) e.currentTarget.setPointerCapture(e.pointerId) }} onPointerMove={move} onMouseDown={button("down")} onMouseUp={button("up")} onWheel={wheel} onKeyDown={key} onKeyUp={key} onBlur={letGo} onContextMenu={(e) => { if (mine) e.preventDefault() }} />
      {why && <div className="absolute inset-0 grid place-content-center justify-items-center p-4 text-center" role="status">
        {now && !now.on && <img src="/art/no-signal.png" alt="" className="pixelated mb-2 size-24" />}
        <p className="max-w-sm text-ui text-muted">{why}</p>
      </div>}
    </main>
  )
}

const whole = () => !!document.fullscreenElement
function Keys({ act, focus }: { act: Watch["act"]; focus: () => void }) {
  const [full, setFull] = useState(whole)
  useEffect(() => { const f = () => setFull(whole()); document.addEventListener("fullscreenchange", f); return () => document.removeEventListener("fullscreenchange", f) }, [])
  const send = (...codes: string[]) => () => { press(act, ...codes); focus() }
  return (
    <div role="toolbar" aria-label="Machine" className="console-tools">
      {document.fullscreenEnabled && <Tool icon={full ? <Minimize aria-hidden /> : <Maximize aria-hidden />} onClick={() => void (whole() ? document.exitFullscreen() : document.documentElement.requestFullscreen()).then(focus)}>{full ? "Leave full screen" : "Full screen"}</Tool>}
      <Tool icon={<Keyboard aria-hidden />} onClick={send("ControlLeft", "AltLeft", "Delete")}>Ctrl+Alt+Del</Tool>
      <Tool icon={<Command aria-hidden />} onClick={send("MetaLeft")}>Windows key</Tool>
    </div>
  )
}
