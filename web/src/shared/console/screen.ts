import type { ScreenInput } from "@/api/types"

/** The Workstation's screen as the console page uses it, whichever way it is reached: remote desktop (desktop.ts), which
 * takes the size of the page and shares a clipboard, or the VM's own VNC screen (vnc.ts), which works from its first boot
 * on, at its own size. */
export type Screen = {
  fits: boolean
  ctrlAltDel(): void
  superKey(): void
  /** Remote desktop puts text on the machine's clipboard; VNC has none and types it. It answers what it could not type. */
  send(text: string): Promise<string>
  focus(): void
  /** Lets go of every key held down there: the focus leaves the screen. */
  release(): void
  /** What it shows now, to be sent to whoever watches. */
  picture(): HTMLCanvasElement | null | undefined
  /** Does here what somebody who helps did on their picture of it. */
  act(input: ScreenInput): void
  close(): void
}

/** What the page is told: the screen is there, it is over (why, when the machine says), the machine copied text. */
export type Heard = { open(): void; over(why?: string): void; copied(text: string): void }

export const socket = (path: string) => `${location.protocol === "https:" ? "wss" : "ws"}://${location.host}${path}`

/** The narrowest desktop worth asking for. In less room the picture shrinks and keeps the room's shape. */
const LEAST = 800
/** The size to ask a desktop for in a place so large: whole and even, as remote desktop takes no other width. */
export function sizeFor(width: number, height: number) {
  const more = Math.max(1, LEAST / Math.max(width, 1))
  const even = (n: number) => Math.min(8192, Math.max(200, Math.floor((n * more) / 2 + 1e-6) * 2))
  return { width: even(width), height: even(height) }
}

const UP = '~!@#$%^&*()_+{}|:"<>?'
/** The key that types c on a VM's own screen, and whether Shift is held for it. The VM gets keys and not characters, and takes
 * them for those of a US keyboard, so nothing else can be typed there. */
export function keyFor(c: string) {
  if (c === "\n") return { key: 0xff0d, shift: false }
  if (c === "\t") return { key: 0xff09, shift: false }
  if (!/^[ -~]$/.test(c)) return
  return { key: c.charCodeAt(0), shift: /[A-Z]/.test(c) || UP.includes(c) }
}
