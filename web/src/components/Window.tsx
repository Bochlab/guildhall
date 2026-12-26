import { useEffect, useId, useLayoutEffect, useRef, type ReactNode } from "react"
import { createPortal } from "react-dom"
import { X } from "lucide-react"
import { Button } from "./ui"

/** A modal over the page, with big one that takes most of it, or with side a drawer beside it. The browser keeps the focus in it and gives it back to what
 * opened it, or to the element back names. Escape and a press beside it close it, but not while busy: an answer still on
 * its way never lands on another window. first is what gets the focus, else the first control. With back null it is a menu,
 * and the page it leads to takes the focus. */
export function Window({ title, line, before, side, big, busy, first, back, onClose, className = "", children }: {
  title: ReactNode; line?: ReactNode; before?: ReactNode; side?: boolean; big?: boolean; busy?: boolean; first?: string; back?: string | null
  onClose: () => void; className?: string; children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const opener = useRef<HTMLElement>(null)
  const id = useId()
  const close = () => { if (!busy) onClose() }
  useLayoutEffect(() => {
    const d = ref.current!
    opener.current = document.activeElement as HTMLElement | null
    // The page keeps the room of its scroll bar, if it has one, and so does not move.
    const page = document.documentElement
    if (!document.querySelector("dialog:modal")) page.style.setProperty("--gutter", innerWidth > page.clientWidth ? "stable" : "auto")
    d.showModal()
    if (first) document.getElementById(first)?.focus()
    return () => d.close()
  }, []) // a window opens once
  // Closing may lead to another address, whose heading takes the focus: what opened the window comes before it.
  useEffect(() => () => {
    if (back !== null) setTimeout(() => { if (document.activeElement?.matches("body, h1")) (back ? document.getElementById(back) : opener.current)?.focus() })
  }, [back])
  return createPortal(
    <dialog ref={ref} role="dialog" aria-labelledby={id} aria-describedby={line ? id + "-line" : undefined} className={`modal ${side ? "side" : big ? "big" : ""} ${className}`}
      // A second Escape would close it whatever a cancel event answers, so the key itself is what is answered.
      onKeyDown={(e) => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close() } }}
      onCancel={(e) => { e.preventDefault(); e.stopPropagation(); close() }}
      // While it is busy no control in it may have the focus, and then the browser closes it at a second Escape.
      onClose={() => { const d = ref.current; if (d && !d.open) { if (busy) d.showModal(); else onClose() } }}
      onPointerDown={(e) => { if (e.target === e.currentTarget) close() }}>
      <div className={side ? "panel" : "window"}>
        {(side || big) && <Button type="button" variant="plain" size="icon-sm" className={side ? "absolute top-3 right-3 z-10" : "absolute top-1 right-1.5 z-10"} onClick={close}><X aria-hidden /><span className="sr-only">Close</span></Button>}
        {before}
        <h2 id={id} className={side ? "mb-1 pr-10 text-lead" : "bar"}>{title}</h2>
        <div className={side ? "contents" : "p-4.5"}>
          {line && <div id={id + "-line"} className="text-ui text-muted">{line}</div>}
          {children}
        </div>
      </div>
    </dialog>, document.body)
}

/** A small form in a window: what it asks for, its one action, and what the server refused. */
export function FormWindow({ title, line, action, busy, error, onSubmit, onCancel, children }: {
  title: string; line: ReactNode; action: string; busy?: boolean; error?: Error | null
  onSubmit: (values: Record<string, string>) => void; onCancel: () => void; children: ReactNode
}) {
  return (
    <Window title={title} line={line} busy={busy} onClose={onCancel}>
      <form onSubmit={(e) => { e.preventDefault(); onSubmit(Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>) }}>
        {children}
        {error && <p role="alert" className="mt-3 text-small text-danger">{error.message}</p>}
        <div className="mt-4 flex justify-end gap-2">
          <Button type="button" variant="plain" disabled={busy} onClick={onCancel}>Cancel</Button>
          <Button type="submit" disabled={busy}>{action}</Button>
        </div>
      </form>
    </Window>
  )
}

/** A window that asks before something that counts. Its action names the outcome, in red when it cannot be undone. */
export function ConfirmWindow({ title, children, extra, action, cancel = "Cancel", tone = "danger", busy, disabled, safeFirst, onConfirm, onCancel }: {
  /** without an action the window only says how things stand, with a single Close */
  title: string; children: ReactNode; extra?: ReactNode; action?: string; cancel?: string; tone?: "danger" | "primary"; busy?: boolean
  /** the action waits, though the window can still be cancelled: what it rests on is not read yet */
  disabled?: boolean; onConfirm?: () => void; onCancel: () => void
  /** focus starts on Cancel, not on the first control, so Enter keeps things as they are (an extra discard comes first) */
  safeFirst?: boolean
}) {
  const id = useId()
  return (
    <Window title={title} line={children} busy={busy} first={safeFirst ? id : undefined} onClose={onCancel} className="max-w-sm">
      {extra /* a field the answer takes, kept out of the description */}
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button id={id} type="button" variant={action ? "plain" : "normal"} disabled={busy} onClick={onCancel}>{action ? cancel : "Close"}</Button>
        {action && <Button type="button" variant={tone} onClick={onConfirm} disabled={busy || disabled}>{action}</Button>}
      </div>
    </Window>
  )
}
