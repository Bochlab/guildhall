import { Check, ChevronDown, List } from "lucide-react"
import { type ReactNode, useId, useState, useSyncExternalStore } from "react"
import { Button } from "@/components/ui"
import { CourseMarkdown } from "./CourseMarkdown"
import { OutlineLines } from "./Outline"

// What the page of every activity shares, a lesson, a quiz or a Range Unit, for a learner, for someone from another LMS
// and in a Preview: the units around it, its title and facts, and what there is to read.

/** The Course around an activity: the page to go back to, and its units, each with where it leads unless it cannot be
 * opened now. */
export type Around = { back: string; label: string; pages?: ReadonlyMap<string, string | undefined>; here: string; units: { key: string; kind: string; title: string; to?: string; done?: boolean }[] }

/** The line above an activity: where it is in its Course, and on a phone the way to its other units. The way back is the
 * breadcrumb. lock: something is on its way, so nothing else may open under it. */
export function ActivityNav({ around: a, lock = false }: { around: Around; lock?: boolean }) {
  if (a.units.length < 2) return null
  return (
    <nav aria-label="Course" className="mb-3 text-small text-muted lg:hidden">
      <PhoneOutline key={a.here} around={a} lock={lock} />
    </nav>
  )
}
const place = (a: Around) => `Unit ${a.units.findIndex((u) => u.key === a.here) + 1} of ${a.units.length}`

/** Keep a long outline out of the page until someone opens it on a narrow screen. */
function PhoneOutline({ around, lock }: { around: Around; lock: boolean }) {
  const [open, setOpen] = useState(false)
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="w-fit cursor-pointer py-1.5 font-semibold text-accent">{place(around)}</summary>
      {open && <UnitList around={around} lock={lock} />}
    </details>
  )
}

/** The Course's outline beside an activity, on a screen wide enough for it. */
export function ActivityOutline({ around: a, lock = false }: { around: Around; lock?: boolean }) {
  if (a.units.length < 2) return null
  return (
    <nav aria-label="Outline" className="panel hidden lg:block">
      <h2 className="section-title mb-1.5">{place(a)}</h2>
      <UnitList around={a} lock={lock} />
    </nav>
  )
}

const outlinePreference = "guildhall-learner-outline"
const wideOutline = "(min-width: 1280px)"
const watchOutlineWidth = (changed: () => void) => {
  const query = matchMedia(wideOutline)
  query.addEventListener("change", changed)
  return () => query.removeEventListener("change", changed)
}

export function useLearnerOutline() {
  const id = useId()
  const wide = useSyncExternalStore(watchOutlineWidth, () => matchMedia(wideOutline).matches, () => false)
  const [preference, setPreference] = useState<boolean | undefined>(() => {
    try {
      const saved = localStorage.getItem(outlinePreference)
      if (saved === "open" || saved === "closed") return saved === "open"
    } catch { /* the preference can still hold for this page */ }
  })
  const open = preference ?? wide
  return {
    id, open, toggle: () => {
      setPreference(!open)
      try { localStorage.setItem(outlinePreference, open ? "closed" : "open") } catch { /* storage may be unavailable */ }
    },
  }
}

export function LearnerOutlineButton({ around, outline }: { around: Around; outline: ReturnType<typeof useLearnerOutline> }) {
  return (
    <Button type="button" variant="normal" className="learner-outline-toggle self-start" aria-expanded={outline.open} aria-controls={outline.id} onClick={outline.toggle}>
      <List aria-hidden className="text-accent" /> <span className="text-accent">Outline</span>
      <span className="font-normal text-muted">{place(around)}</span>
      <ChevronDown aria-hidden className={outline.open ? "rotate-180 text-accent" : "text-accent"} />
    </Button>
  )
}

export function LearnerOutline({ around, outline, lock }: { around: Around; outline: ReturnType<typeof useLearnerOutline>; lock: boolean }) {
  return (
    <nav id={outline.id} aria-label="Outline" hidden={!outline.open} className="learner-outline panel">
      <h2 className="section-title mb-1.5">{place(around)}</h2>
      <UnitList around={around} lock={lock} />
    </nav>
  )
}

function UnitList({ around: a, lock }: { around: Around; lock: boolean }) {
  return (
    <div className="max-h-[45dvh] overflow-y-auto text-ink">
      <OutlineLines label="Outline" lines={a.units.map((u) => ({
        key: u.key, kind: u.kind, title: u.title, to: lock ? undefined : u.to, here: u.key === a.here,
        state: u.done && <span className="text-green"><Check className="size-4" aria-hidden /><span className="sr-only">Done</span></span>,
      }))} />
    </div>
  )
}

export function ActivityHead({ title, line, children, actions }: { title: string; line: ReactNode; children: ReactNode; actions?: ReactNode }) {
  return (
    <>
      {actions ? <div className="learner-activity-heading"><h1>{title}</h1>{actions}</div> : <h1>{title}</h1>}
      {line && <p className="mt-0.5 text-muted">{line}</p>}
      <ul className="mt-2 mb-4.5 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-small text-muted max-sm:grid max-sm:grid-cols-[auto_auto] max-sm:justify-start" aria-label="At a glance">{children}</ul>
    </>
  )
}

type ReadingFrom = { title: string; text: string; courseId: number; files?: string; path: string }
/** The Markdown of an activity, without the title it often opens with, which the page shows already. */
export const ReadingText = ({ title, text, headingStart = 3, ...from }: ReadingFrom & { headingStart?: 2 | 3 }) => <CourseMarkdown {...from} headingStart={headingStart} text={text.replace(new RegExp(`^\\s*#\\s+${title.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*\\n`), "")} />

/** What an activity gives to read. */
export const Reading = ({ heading, ...from }: ReadingFrom & { heading: string }) => (
  <section className="panel" aria-label={heading || "Page"}>
    {heading && <h2 className="section-title mb-2">{heading}</h2>}
    <ReadingText {...from} headingStart={heading ? 3 : 2} />
  </section>
)
