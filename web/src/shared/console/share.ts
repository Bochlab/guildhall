import { type RefObject, useEffect, useState } from "react"
import type { ShareMessage, Watcher } from "@/api/types"
import { type Screen, socket } from "./screen"

const SOON = 200, LATER = 500 // how often a screen is looked at while somebody waits for its next picture, and once it is still
const MOST = 3_500_000 // Guildhall takes 4 MB

const shot = (c: HTMLCanvasElement, quality: number) => new Promise<Blob | null>((is) => c.toBlob(is, "image/webp", quality))

/** Shows this screen to whoever runs the Simulation and asks for it, and does here what they do there. on: the screen is
 * open. It answers who is there, which the page has to say. */
export function useShare(range: number, screen: RefObject<Screen | null>, on: boolean) {
  const [who, setWho] = useState<Watcher[]>([])
  useEffect(() => {
    if (!on) return
    let ws: WebSocket, gone = false, tries = 0, retry = 0, look = 0
    let last = new Uint8Array()
    const send = (whole: boolean, still = 0) => {
      clearTimeout(look)
      look = window.setTimeout(async () => {
        const to = ws, canvas = screen.current?.picture()
        let b = canvas?.width ? await shot(canvas, 0.75) : null
        if (b && b.size > MOST) b = await shot(canvas!, 0.3)
        const now = b && b.size <= MOST ? new Uint8Array(await b.arrayBuffer()) : undefined
        if (gone || to !== ws || to.readyState !== WebSocket.OPEN) return
        if (!now || (!whole && now.length === last.length && now.every((x, i) => x === last[i]))) return send(whole, still + 1)
        last = now
        to.send(now)
      }, still > 5 ? LATER : SOON)
    }
    const open = () => {
      ws = new WebSocket(socket(`/api/ranges/${range}/share`))
      ws.onopen = () => { tries = 0 }
      ws.onmessage = (e: MessageEvent<string>) => {
        const m = JSON.parse(e.data) as ShareMessage
        if (m.who) setWho(m.who)
        if (m.next) send(!!m.whole)
        if (m.input) screen.current?.act(m.input)
        if (m.release) screen.current?.release()
      }
      ws.onclose = () => {
        clearTimeout(look)
        if (gone) return
        setWho([])
        retry = window.setTimeout(open, Math.min(30_000, 1000 * 2 ** tries++))
      }
    }
    open()
    return () => { gone = true; clearTimeout(look); clearTimeout(retry); ws.close(); setWho([]) }
  }, [range, screen, on])
  return who
}

const DOES: Record<string, string> = { watch: "watches your screen", control: "helps on your screen: you both have its keyboard and pointer", remote: "is connected to your Workstation" }
/** Who is at a participant's Workstation, in the participant's words: those who do the same together. */
export const whoIsThere = (who: Watcher[]) =>
  ["control", "remote", "watch"].flatMap((does) => {
    const names = who.filter((w) => w.does === does).map((w) => w.name)
    if (!names.length) return []
    const words = names.length > 1 ? DOES[does].replace(/^watches/, "watch").replace(/^helps/, "help").replace(/^is/, "are") : DOES[does]
    return [`${new Intl.ListFormat("en").format(names)} ${words}.`]
  }).join(" ")
