import { RotateCw, X } from "lucide-react"
import { useCallback, useEffect, useRef, useState } from "react"
import { api } from "@/api/client"
import type { Console as VncTicket, Desktop } from "@/api/types"
import { Button } from "@/components/ui"
import type { Screen } from "./screen"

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
