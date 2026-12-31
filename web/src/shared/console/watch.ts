import { useCallback, useEffect, useRef, useState } from "react"
import type { ScreenInput, WatchMessage, WatchRequest } from "@/api/types"
import { socket } from "./screen"

/** The picture of a participant's screen, as it changes, and who is there. at: the address of their Range in a Simulation. */
export function useWatch(at: string) {
  const canvas = useRef<HTMLCanvasElement>(null), ws = useRef<WebSocket>(undefined)
  const [now, setNow] = useState<WatchMessage>()
  const [seen, setSeen] = useState(false) // a picture has come since the participant opened it
  const say = useCallback((m: WatchRequest) => { if (ws.current?.readyState === WebSocket.OPEN) ws.current.send(JSON.stringify(m)) }, [])
  useEffect(() => {
    let gone = false, tries = 0, retry = 0
    const open = () => {
      const mine = ws.current = new WebSocket(socket(at + "/watch"))
      mine.binaryType = "blob"
      mine.onopen = () => { tries = 0; say({ next: true }) }
      mine.onmessage = async (e: MessageEvent<string | Blob>) => {
        if (typeof e.data === "string") {
          const m = JSON.parse(e.data) as WatchMessage
          setNow(m)
          if (!m.on) setSeen(false)
          return
        }
        try {
          const picture = await createImageBitmap(e.data), c = canvas.current
          if (gone) return
          if (c) {
            if (c.width !== picture.width || c.height !== picture.height) { c.width = picture.width; c.height = picture.height }
            c.getContext("2d")!.drawImage(picture, 0, 0)
          }
          picture.close()
          setSeen(true)
        } catch { /* the next one may be whole */ }
        say({ next: true })
      }
      mine.onclose = () => {
        if (gone) return
        setNow(undefined)
        setSeen(false)
        retry = window.setTimeout(open, Math.min(30_000, 1000 * 2 ** tries++))
      }
    }
    open()
    return () => { gone = true; clearTimeout(retry); ws.current?.close() }
  }, [at, say])
  return {
    canvas, now, seen,
    control: useCallback((on: boolean) => say({ control: on }), [say]),
    act: useCallback((input: ScreenInput) => say({ input }), [say]),
  }
}
export type Watch = ReturnType<typeof useWatch>

/** Presses these keys together, and lets them go again. */
export function press(act: Watch["act"], ...codes: string[]) {
  for (const code of codes) act({ do: "key", code })
  for (const code of codes.toReversed()) act({ do: "keyup", code })
}
