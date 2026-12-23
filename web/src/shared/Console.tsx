import RFB from "@novnc/novnc"
import { useEffect, useRef, useState } from "react"
import { Link, useParams } from "react-router"
import { ArrowLeft, Maximize, RotateCw } from "lucide-react"
import { api } from "@/api/client"
import type { Console as ConsoleTicket } from "@/api/types"
import { Button, PlainHTTPBanner } from "@/components/ui"

/** The Workstation's Ludus VM console over noVNC, full window in its own tab. noVNC loads with this page only. */
export function Console({ back }: { back?: string }) {
  const { id } = useParams()
  const screen = useRef<HTMLDivElement>(null)
  const rfb = useRef<RFB>(null)
  const [status, setStatus] = useState("Connecting...")
  const [attempt, setAttempt] = useState(0) // a ticket works once, so reconnecting asks for a new one
  const [lost, setLost] = useState(false)
  useEffect(() => { document.title = "Workstation console - Guildhall" }, [])
  useEffect(() => {
    let stopped = false
    setLost(false)
    setStatus("Connecting...")
    api<ConsoleTicket>(`/api/ranges/${id}/console`, {})
      .then(({ path, password }) => {
        if (stopped || !screen.current) return
        const url = `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}${path}`
        const r = new RFB(screen.current, url, { credentials: { password }, wsProtocols: ["binary"] })
        r.scaleViewport = true
        r.addEventListener("connect", () => setStatus("Connected"))
        r.addEventListener("disconnect", (e) => {
          const clean = (e as CustomEvent<{ clean: boolean }>).detail.clean
          setStatus(clean ? "Disconnected" : "Connection lost.")
          setLost(true)
        })
        rfb.current = r
      })
      .catch((e: Error) => { setStatus(e.message); setLost(true) })
    return () => { stopped = true; rfb.current?.disconnect() }
  }, [id, attempt])
  const connected = status === "Connected"
  return (
    <div className="flex h-[100dvh] flex-col">
      <PlainHTTPBanner />
      <header className="flex flex-wrap items-center gap-3 border-b bg-panel px-4 py-2">
        <div>
          <h1>Workstation console</h1>
          <p className="text-small text-muted">Your Workstation's screen. There is no clipboard: to copy and paste, use the .rdp file over WireGuard.</p>
        </div>
        <span role="status" className="ml-2 inline-flex items-center gap-1.5 text-small text-muted">
          <span className={`dot ${connected ? "" : lost ? "bad" : "warn animate-pulse"}`} aria-hidden />{status}
        </span>
        <span className="flex-1" />
        <Button variant="normal" size="sm" disabled={!connected} onClick={() => rfb.current?.sendCtrlAltDel()}>Send Ctrl+Alt+Del</Button>
        <Button variant="plain" size="sm" onClick={() => screen.current?.requestFullscreen?.()}><Maximize aria-hidden /> Full screen</Button>
        <Button variant="plain" size="sm" asChild><Link to={back ?? `/ranges?range=${id}`}><ArrowLeft aria-hidden /> {back ? "Range Unit" : "Ranges"}</Link></Button>
      </header>
      <div className="relative flex-1 bg-art">
        <div ref={screen} className="absolute inset-0" role="region" aria-label="Workstation screen" />
        {lost && (
          <div className="absolute inset-0 grid place-items-center bg-art p-4">
            <section className="window w-full max-w-sm text-center" aria-labelledby="lost-title">
              <div className="p-5">
                <img src="/art/no-signal.png" alt="" aria-hidden className="pixelated mx-auto mb-2 size-24" onError={(e) => { e.currentTarget.style.display = "none" }} />
                <h2 id="lost-title" className="mb-1 text-lead font-bold">{status === "Disconnected" ? "Console closed" : "No signal"}</h2>
                <p className="mb-4 text-small text-muted">{status === "Disconnected" || status === "Connection lost." ? "The console is no longer connected to your Workstation." : status}</p>
                <Button onClick={() => setAttempt(attempt + 1)}><RotateCw aria-hidden /> Reconnect</Button>
              </div>
            </section>
          </div>
        )}
      </div>
    </div>
  )
}
