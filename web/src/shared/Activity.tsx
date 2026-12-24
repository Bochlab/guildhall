import { Check } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link } from "react-router"
import { CourseMarkdown } from "./CourseMarkdown"
import { OutlineLines } from "./Outline"

// What the page of every activity shares, a lesson, a quiz or a Range Unit, for a learner, for someone from another LMS
// and in a Preview: the units around it, its title and facts, and what there is to read.

/** The Course around an activity: the page to go back to, and its units, each with where it leads unless it cannot be
 * opened now. */
export type Around = { back: string; label: string; here: string; units: { key: string; kind: string; title: string; to?: string; done?: boolean }[] }

/** The line above an activity: where it is in its Course, and its neighbors. The way back is the breadcrumb. lock: something is on its way, so nothing else may open under it; ahead: the activity
 * shows its own Next. */
export function ActivityNav({ around: a, lock = false, ahead = false }: { around: Around; lock?: boolean; ahead?: boolean }) {
  const at = a.units.findIndex((u) => u.key === a.here)
  const way = (word: string, u?: Around["units"][number]) => u && !lock && (u.to
    ? <Link to={u.to} className="hover:text-accent">{word}: {u.title}</Link>
    : <span>{word}: {u.title}</span>)
  return (
    <nav aria-label="Course" className="mb-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-small text-muted">
      <span>Unit {at + 1} of {a.units.length}</span>
      <span className="flex-1" />
      {way("Previous", a.units[at - 1])}
      {!ahead && way("Next", a.units[at + 1])}
      {a.units.length > 1 && <PhoneOutline key={a.here} around={a} lock={lock} />}
    </nav>
  )
}

/** Keep a long outline out of the page until someone opens it on a narrow screen. */
function PhoneOutline({ around, lock }: { around: Around; lock: boolean }) {
  const [open, setOpen] = useState(false)
  return (
    <details className="basis-full lg:hidden" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="w-fit cursor-pointer py-1.5 font-semibold text-accent">Outline</summary>
      {open && <UnitList around={around} lock={lock} />}
    </details>
  )
}

/** The Course's outline beside an activity, on a screen wide enough for it. */
export function ActivityOutline({ around: a, lock = false }: { around: Around; lock?: boolean }) {
  if (a.units.length < 2) return null
  return (
    <nav aria-label="Outline" className="panel hidden lg:block">
      <h2 className="section-title mb-1.5">Outline</h2>
      <UnitList around={a} lock={lock} />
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

export function ActivityHead({ title, line, children }: { title: string; line: ReactNode; children: ReactNode }) {
  return (
    <>
      <h1>{title}</h1>
      <p className="mt-0.5 text-muted">{line}</p>
      <ul className="mt-2 mb-4.5 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-small text-muted max-sm:grid max-sm:grid-cols-[auto_auto] max-sm:justify-start" aria-label="At a glance">{children}</ul>
    </>
  )
}

/** What an activity gives to read: its Markdown, without the title it often opens with, which the page shows already. */
export function Reading({ heading, title, text, beside, ...from }: { heading: string; title: string; text: string; /** beside the text it is made of: it stays in view and scrolls by itself */ beside?: boolean; courseId: number; files?: string; path: string }) {
  const body = text.replace(new RegExp(`^\\s*#\\s+${title.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*\\n`), "")
  return (
    <section className={beside ? "panel p-0 @min-[840px]:sticky @min-[840px]:top-19" : "panel"} aria-labelledby="reading-title">
      <div className={beside ? "p-4.5 @min-[840px]:max-h-[calc(100dvh-6rem)] @min-[840px]:overflow-y-auto" : undefined}>
        <h2 id="reading-title" className="section-title mb-2">{heading}</h2>
        <CourseMarkdown {...from} text={body} />
      </div>
    </section>
  )
}
