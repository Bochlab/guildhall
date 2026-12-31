import "@devolutions/iron-remote-desktop"
import type { ClipboardData, InputTransaction, Session, SessionBuilder, UserInteraction } from "@devolutions/iron-remote-desktop"
import { Backend, clientName, credentialsCallback, displayControl, enableCredssp, init } from "@devolutions/iron-remote-desktop-rdp"
import type { Desktop, ScreenInput } from "@/api/types"
import { scancodeOf } from "./input"
import { type Heard, type Screen, sizeFor, socket } from "./screen"

let ready: Promise<unknown> | undefined
/** How long a machine may take to show its desktop before its plain screen is opened instead. */
const PATIENCE = 30_000

/** The machine's remote desktop, in place, as large as that is and whenever it changes. It fails when there is none to be
 * had, before the page is told anything. */
export async function openDesktop(place: HTMLElement, { path, username, password, windows }: Desktop, heard: Heard): Promise<Screen> {
  await (ready ??= init("WARN").catch((e: unknown) => { ready = undefined; throw e })) // so that Reconnect loads it again
  let session: Session | undefined
  let last: ClipboardData | undefined
  const text = (d: ClipboardData) => { const t = d.items().find((i) => i.mimeType() === "text/plain")?.value(); if (typeof t === "string" && t) heard.copied(t) }
  // The component keeps its session to itself and has no clipboard over plain HTTP, so this stands between it and the client.
  const Watched = function () {
    const b = new Backend.SessionBuilder() as unknown as SessionBuilder
    let shares = false
    return new Proxy(b, {
      get(_, name: keyof SessionBuilder) {
        if (name === "remoteClipboardChangedCallback") return (then: (d: ClipboardData) => void) => { shares = true; b.remoteClipboardChangedCallback((d) => { text(d); then(d) }) }
        if (name === "connect") return async () => {
          if (!shares) {
            b.remoteClipboardChangedCallback(text)
            b.forceClipboardUpdateCallback(() => { void session?.onClipboardPaste(last ?? new Backend.ClipboardData() as unknown as ClipboardData) })
          }
          return session = await b.connect()
        }
        return (...a: unknown[]) => (b[name] as (...a: unknown[]) => unknown).apply(b, a)
      },
    })
  } as unknown as typeof Backend.SessionBuilder

  const el = document.createElement("iron-remote-desktop") as HTMLElement & { module: unknown }
  el.module = { ...Backend, SessionBuilder: Watched }
  el.setAttribute("scale", "fit")
  el.setAttribute("flexcenter", "true")
  el.setAttribute("verbose", "false")
  el.className = "block size-full"
  const ui = await new Promise<UserInteraction>((is) => {
    el.addEventListener("ready", (e) => is((e as CustomEvent<{ irgUserInteraction: UserInteraction }>).detail.irgUserInteraction), { once: true })
    place.replaceChildren(el)
  })
  // The component takes the focus whenever the pointer comes over it. Somebody who types an answer keeps it.
  el.shadowRoot?.addEventListener("mouseenter", (e) => { if (document.activeElement?.matches("input, textarea, select")) e.stopPropagation() }, true)
  const room = () => sizeFor(place.clientWidth, place.clientHeight)
  let asked = room()
  const connecting = ui.connect(ui.configBuilder()
    .withDestination("workstation:3389").withProxyAddress(socket(path)).withAuthToken("none") // the path says all that Guildhall goes by
    .withDesktopSize(asked)
    .withExtension(credentialsCallback(() => ({ username, password })))
    .withExtension(enableCredssp(windows))
    .withExtension(displayControl(true))
    .withExtension(clientName("guildhall"))
    .build())
  let late = 0
  const info = await Promise.race([connecting, new Promise<never>((_, no) => { late = window.setTimeout(() => no(new Error("the remote desktop took too long")), PATIENCE) })])
    .catch((e: unknown) => { connecting.then(() => ui.shutdown(), () => {}); throw e }) // one that comes after all is not wanted
    .finally(() => clearTimeout(late))
  ui.setVisibility(true)
  const canvas = () => el.shadowRoot?.querySelector("canvas")
  let soon = 0
  const fit = new ResizeObserver(() => {
    ui.setScale(1) // at once, as a picture; then the machine draws it anew at that size
    clearTimeout(soon)
    soon = window.setTimeout(() => {
      const want = room()
      if (!place.clientWidth || (want.width === asked.width && want.height === asked.height)) return
      asked = want
      ui.resize(want.width, want.height)
      ui.setScale(1) // it goes back to full size with that, though the machine still takes a moment
    }, 250)
  })
  fit.observe(place)
  // The picture gets its new size once the machine draws at it, a slow one seconds later: only then does it fit again.
  const redrawn = new MutationObserver(() => ui.setScale(1))
  if (canvas()) redrawn.observe(canvas()!, { attributeFilter: ["width", "height"] })
  const end = () => { clearTimeout(soon); fit.disconnect(); redrawn.disconnect() }
  info.run().then((why) => { end(); heard.over(why.reason()) }, () => { end(); heard.over("The connection to the machine was lost.") })
  heard.open()
  return {
    fits: true,
    ctrlAltDel: () => ui.ctrlAltDel(),
    superKey: () => ui.metaKey(),
    async send(t) {
      last = new Backend.ClipboardData() as unknown as ClipboardData
      last.addText("text/plain", t)
      await session?.onClipboardPaste(last)
      return ""
    },
    focus: () => canvas()?.focus({ preventScroll: true }),
    release: () => session?.releaseAllInputs(),
    picture: canvas,
    act(i) {
      const events = did(i, canvas())
      if (!events.length || !session) return
      const all = new Backend.InputTransaction()
      for (const e of events) all.addEvent(e)
      session.applyInputs(all as unknown as InputTransaction)
    },
    close: () => { end(); try { ui.shutdown() } catch { /* over already */ } },
  }
}

const PIXELS = 0 // how far a wheel turned is told in them
/** What somebody did, as remote desktop has it. */
function did(i: ScreenInput, c?: HTMLCanvasElement | null) {
  const { DeviceEvent: E } = Backend, key = scancodeOf(i.code)
  const to = () => E.mouseMove(Math.round((i.x ?? 0) * ((c?.width ?? 1) - 1)), Math.round((i.y ?? 0) * ((c?.height ?? 1) - 1)))
  switch (i.do) {
    case "move": return [to()]
    case "down": return [to(), E.mouseButtonPressed(i.button ?? 0)]
    case "up": return [to(), E.mouseButtonReleased(i.button ?? 0)]
    case "wheel": return [to(), E.wheelRotations(true, -(i.by ?? 0), PIXELS)]
    case "key": return key ? [E.keyPressed(key)] : []
    case "keyup": return key ? [E.keyReleased(key)] : []
  }
}
