import RFB from "@novnc/novnc"
import type { Console } from "@/api/types"
import { type Heard, keyFor, type Screen, socket } from "./screen"

const CTRL = 0xffe3, SHIFT = 0xffe1, ALT = 0xffe9, SUPER = 0xffeb

/** The VM's own screen over Ludus, in place. */
export function openVnc(place: HTMLElement, { path, password }: Console, heard: Heard): Screen {
  const r = new RFB(place, socket(path), { credentials: { password }, wsProtocols: ["binary"] })
  r.scaleViewport = true
  r.background = "transparent"
  r.addEventListener("connect", () => heard.open())
  r.addEventListener("disconnect", (e) => heard.over((e as CustomEvent<{ clean: boolean }>).detail.clean ? undefined : "The connection to the machine was lost."))
  return {
    fits: false,
    ctrlAltDel: () => r.sendCtrlAltDel(),
    superKey: () => r.sendKey(SUPER, "MetaLeft"),
    async send(text) {
      const not = new Set<string>()
      for (const c of text.replaceAll("\r\n", "\n")) {
        const k = keyFor(c)
        if (!k) { not.add(c); continue }
        if (k.shift) r.sendKey(SHIFT, "ShiftLeft", true)
        r.sendKey(k.key, null)
        if (k.shift) r.sendKey(SHIFT, "ShiftLeft", false)
        await new Promise((go) => setTimeout(go, 12)) // a VM drops keys that come at once
      }
      return [...not].join(" ")
    },
    focus: () => r.focus(),
    release: () => [CTRL, SHIFT, ALT, SUPER].forEach((k) => r.sendKey(k, null, false)),
    close: () => r.disconnect(),
  }
}
