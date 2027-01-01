import { ArrowRight, ChevronUp, Minus, Network } from "lucide-react"
import { useEffect, useId, useLayoutEffect, useRef, useState } from "react"
import { Link } from "react-router"
import type { Range } from "@/api/types"
import { Button, Loading, ReadError } from "@/components/ui"
import { mayExtend } from "@/lib/countdown"
import { rangeUnits, unitHref } from "@/lib/course"
import { Detail } from "./Range"
import { DeployProgress, UnitLaunch, useRangeLaunchPending, useRangeStatus, useWorkedRange, type OpenCourse } from "./RangeUnit"
import { busy } from "./RangeState"
import "./learner-activity.css"

/** Whether the panel is open, kept by a page that shows it in another place once its activity has opened. */
export type Panel = [open: boolean, setOpen: (open: boolean) => void]

export function CourseRanges({ course, locked = false, panel }: { course: OpenCourse; locked?: boolean; panel?: Panel }) {
  const c = course.data
  if (c.style === "ctf" || !rangeUnits(c.units).length) return null
  return <RangeShortcut key={`${c.id}/${c.exam?.assignmentId ?? 0}`} course={course} locked={locked} panel={panel} />
}

function RangeShortcut({ course, locked, panel }: { course: OpenCourse; locked: boolean; panel?: Panel }) {
  const c = course.data
  const units = rangeUnits(c.units)
  const own = useState(false)
  const [open, setOpen] = panel ?? own
  const [used, setUsed] = useState(open)
  const [shownRange, setShownRange] = useState<number>()
  const selectionKey = `guildhall-range-unit/${c.id}/${c.exam?.assignmentId ?? 0}`
  const [selected, setSelected] = useState(() => {
    try { return sessionStorage.getItem(selectionKey) ?? undefined } catch { return undefined }
  })
  const [refused, setRefused] = useState(false)
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const minimize = useRef<HTMLButtonElement>(null)
  const focusCard = useRef(open)
  const unit = units.find((u) => u.key === selected) ?? units.find((u) => u.range && busy(u.range.state)) ??
    units.find((u) => u.range) ?? units.find((u) => !u.blocked) ?? units[0]
  const r = unit.range
  const rangeId = r?.id
  useEffect(() => { if (open) setShownRange(rangeId) }, [open, rangeId])
  const launching = useRangeLaunchPending(c.slug)
  const status = useRangeStatus(used && !course.isError)
  const [, setWorked] = useWorkedRange()
  const close = () => {
    setOpen(false)
    const focused = document.activeElement
    if (dialog.current?.contains(focused)) trigger.current?.focus({ preventScroll: true })
    // A last-slot confirmation may still be closing when the launch is accepted.
    requestAnimationFrame(() => {
      if (document.activeElement === document.body) trigger.current?.focus({ preventScroll: true })
    })
  }
  useEffect(() => {
    if (!open) return
    function dismiss(event: PointerEvent) {
      const target = event.target
      // A confirmation dialog may be outside the Range panel.
      if (target instanceof Element && !trigger.current?.contains(target) && !target.closest("dialog")) setOpen(false)
    }
    document.addEventListener("pointerdown", dismiss)
    return () => document.removeEventListener("pointerdown", dismiss)
  }, [open, setOpen])
  useLayoutEffect(() => {
    if (dialog.current?.open && focusCard.current) {
      focusCard.current = false
      dialog.current.scrollTop = 0
      minimize.current?.focus({ preventScroll: true })
    }
  }, [open])

  const state = course.isError ? "Course read failed" : r ? rangeStatus(r) : launching ? "Launching" : refused ? "Launch refused" : ""
  return (
    <div className="course-range-shortcut">
      <Button ref={trigger} type="button" variant="normal" className="course-range-dock" aria-haspopup="dialog"
        aria-expanded={open} aria-controls={used ? id : undefined}
        onClick={() => {
          if (open) { close(); return }
          setSelected(unit.key)
          setUsed(true)
          focusCard.current = true
          setOpen(true)
        }}>
        <Network aria-hidden /> Range
        {state && <span className="course-range-status" data-state={refused || course.isError ? "failed" : r?.state}>{state}</span>}
        <ChevronUp className={open ? "rotate-180 text-accent" : "text-accent"} aria-hidden />
      </Button>
      <span className="sr-only" role="status">{state}</span>

      {used && (
        <dialog ref={dialog} open={open} id={id} role="dialog" aria-labelledby={id + "-title"} className="course-range-card"
          onBlur={(e) => {
            // A floating panel can cover the next lesson control in the tab order.
            const next = e.relatedTarget
            if (next instanceof Element && next !== trigger.current && !next.closest("dialog")) setOpen(false)
          }}
          onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); e.preventDefault(); close() } }}>
          <div className="course-range-card-content panel">
            <header className="mb-2 flex items-center justify-between gap-2">
              <h2 id={id + "-title"} className="section-title">Course Ranges</h2>
              <Button ref={minimize} type="button" variant="plain" size="icon-sm" onClick={close}>
                <Minus aria-hidden /><span className="sr-only">Minimize Course Ranges</span>
              </Button>
            </header>
            {course.isError ? <ReadError what="This Course" error={course.error} onRetry={() => course.refetch()} retrying={course.isFetching} /> : <>
              {units.length > 1 ? (
                <div className="mb-2">
                  <label htmlFor={id + "-unit"} className="mb-1 block text-small font-semibold">Range Unit</label>
                  <select id={id + "-unit"} className="input w-full" value={unit.key} disabled={launching}
                    onChange={(e) => {
                      const chosen = e.target.value
                      setSelected(chosen)
                      setRefused(false)
                      try { sessionStorage.setItem(selectionKey, chosen) } catch { /* keep the selection on this page */ }
                    }}>
                    {units.map((u) => <option key={u.key} value={u.key}>{u.title}{u.range && ` · ${rangeStatus(u.range)}`}</option>)}
                  </select>
                </div>
              ) : <p className="mb-1 text-small font-semibold">{unit.title}</p>}
              {unit.moveOn === "NotApplicable" && <p className="mb-2 text-small text-muted">Optional practice</p>}
              {!r ? (
                <>
                  {status.isError && <ReadError what="Range availability" error={status.error} onRetry={() => status.refetch()} retrying={status.isFetching} />}
                  {status.data ? (
                    <UnitLaunch key={unit.key} slug={c.slug} version={c.id} u={unit} usage={status.data.usage} withArt={false}
                      locked={locked || status.isError} onLaunchResult={(error) => {
                        setRefused(!!error)
                        if (dialog.current?.open && document.activeElement === document.body) {
                          minimize.current?.focus({ preventScroll: true })
                        }
                      }} />
                  ) : !status.isError && <Loading what="Range availability" />}
                </>
              ) : (open || shownRange === r.id) && (
                <div className="grid gap-3">
                  {busy(r.state) && <p className="text-small text-muted">Keep reading while the Range finishes its current operation.</p>}
                  {r.state === "deployed" && <p className="text-small text-muted">{r.login
                    ? "Use the access controls below to work in the Range in a separate tab."
                    : "Use WireGuard to reach the Range with your own tools."}</p>}
                  <DeployProgress r={r} />
                  <Detail key={r.id} r={r} showOwner={false} canExtend={mayExtend(r, status.data?.usage)} compact showInstructions={false} stale={locked && "Wait for the current lesson action to finish."} onOpen={() => setWorked(r.id)} />
                </div>
              )}
              <Button asChild variant="plain" size="sm" className="mt-2" tabIndex={locked || launching ? -1 : undefined} aria-disabled={locked || launching || undefined}>
                <Link to={unitHref(c, unit)} onClick={(e) => { if (locked || launching) e.preventDefault() }}>Open Range Unit <ArrowRight aria-hidden /></Link>
              </Button>
            </>}
          </div>
        </dialog>
      )}
    </div>
  )
}

function rangeStatus(r: Range) {
  switch (r.state) {
    case "queued": return r.position ? `Queued · #${r.position}` : "Queued"
    case "deploying": return r.progress?.steps ? `Deploying · ${r.progress.step}/${r.progress.steps}` : "Deploying"
    case "snapshotting": return "Saving start"
    default: return r.state.charAt(0).toUpperCase() + r.state.slice(1)
  }
}
