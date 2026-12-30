import { ArrowRight, Bookmark, BookmarkCheck, Route } from "lucide-react"
import { useState, useSyncExternalStore } from "react"
import { Link } from "react-router"
import type { HomeCourse } from "@/api/types"
import { Button } from "@/components/ui"
import { courseHref, STANDING, unitHref } from "@/lib/course"
import { keep, kept } from "@/lib/kept"
import { studyPaths } from "@/lib/paths"
import { useMe } from "./me"

function subscribe(update: () => void) {
  window.addEventListener("storage", update)
  window.addEventListener("guildhall-saved", update)
  return () => {
    window.removeEventListener("storage", update)
    window.removeEventListener("guildhall-saved", update)
  }
}

// Only version IDs live on this device. Resolve names and links against today's grants.
export function useSaved() {
  const person = useMe()?.id
  const key = `saved-${person}`
  const read = () => person ? kept(key) ?? "" : ""
  const ids = useSyncExternalStore(subscribe, read)
  const [error, setError] = useState(false)
  function toggle(id: number | string) {
    if (!person) return
    const current = new Set(read().split(",").filter(Boolean))
    if (!current.delete(String(id))) current.add(String(id))
    const next = [...current].join(",")
    keep(key, next)
    setError(read() !== next)
    window.dispatchEvent(new Event("guildhall-saved"))
  }
  const selected = new Set(ids.split(","))
  return { ready: !!person, saved: (id: number | string) => selected.has(String(id)), toggle, error }
}

export function StorageError() {
  return <p className="text-small" role="alert">This browser couldn’t update saved items. Allow site storage and try again.</p>
}

export function SaveCourse({ id, bookmarks }: { id: number; bookmarks: ReturnType<typeof useSaved> }) {
  const { ready, saved, toggle, error } = bookmarks
  const active = saved(id)
  return <>
    <Button variant="normal" disabled={!ready} onClick={() => toggle(id)}>
      {active ? <><BookmarkCheck aria-hidden />Remove from saved</> : <><Bookmark aria-hidden />Save for later</>}
    </Button>
    <p className="basis-full text-small text-muted" role="status">
      {active ? <>Saved to <Link className="underline" to="/">Home</Link> in this browser. Saving leaves progress unchanged.</> :
        "Start to track progress on Home, or save to Home in this browser."}
    </p>
    {error && <StorageError />}
  </>
}

export function RemoveSaved({ id, title, toggle }: {
  id: string | number; title: string; toggle: (id: string | number) => void
}) {
  const label = `Remove ${title} from saved ${typeof id === "string" ? "paths" : "Courses"}`
  return <Button variant="plain" size="icon" onClick={() => toggle(id)} aria-label={label} title={label}>
    <BookmarkCheck aria-hidden />
  </Button>
}

export function MyLearning({ courses = [], current }: { courses?: HomeCourse[]; current?: number }) {
  const { saved, toggle, error } = useSaved()
  const others = courses.filter((c) => c.id !== current)
  const active = others.filter((c) => c.status === "in_progress").sort((a, b) => (a.order ?? Infinity) - (b.order ?? Infinity))
  const later = others.filter((c) => saved(c.id) && c.status === "not_started")
  const completed = others.filter((c) => c.status === "passed").sort((a, b) => a.title.localeCompare(b.title))
  const paths = studyPaths(courses).filter((path) => saved(path.key))
  if (!paths.length && !active.length && !later.length && !completed.length) return null

  function courseRow(c: HomeCourse) {
    return <li key={c.id} className="flex items-center gap-1">
      <Link className="home-learning-link" to={c.next ? unitHref(c.slug, c.next) : courseHref(c.slug)}>
        <img className="hidden h-14 w-24 rounded-md object-cover sm:block" alt="" loading="lazy" src={c.banner ? `/api/courses/${c.id}/files/banner.png` : "/art/banner-generic.png"} />
        <span>
          <span className="block text-small text-muted">{saved(c.id) && "Saved Course · "}{STANDING[c.status]?.[0]}</span>
          <strong>{c.title}</strong>
          {c.next && <span className="block text-small">{c.next.title} · {c.next.unitsPassed ?? 0} of {c.next.units ?? 0} done</span>}
          {c.status === "in_progress" && !c.next && <span className="block text-small">Open the Course to check availability</span>}
        </span>
        <span className="inline-flex items-center gap-1 text-small font-semibold text-accent">
          {c.status === "passed" ? "Review" : c.next ? "Continue" : c.status === "in_progress" ? "Open" : "Preview"} <ArrowRight className="size-4" aria-hidden />
        </span>
      </Link>
      {saved(c.id) && <RemoveSaved id={c.id} title={c.title} toggle={toggle} />}
    </li>
  }
  return (
    <section className="home-box" aria-labelledby="learning-title">
      <h2 className="section-title mb-2" id="learning-title">My learning</h2>
      <ul className="divide-y divide-border">
        {paths.map((path) => <li key={path.key} className="flex items-center gap-1">
          <Link className="home-learning-link" to={`/campaigns/explore/${path.key}`}>
            <span>
              <span className="block text-small text-muted">Saved path · {path.courses.filter((c) => c.status === "passed").length} of {path.courses.length} Courses done</span>
              <strong>{path.title}</strong>
            </span>
            <span className="home-open-path text-small font-semibold"><Route className="size-4" aria-hidden />Open Path</span>
          </Link>
          <RemoveSaved id={path.key} title={path.title} toggle={toggle} />
        </li>)}
        {active.map(courseRow)}
        {later.map(courseRow)}
      </ul>
      {completed.length > 0 && <details className="mt-1">
        <summary className="py-2 text-small font-semibold text-muted">Completed ({completed.length})</summary>
        <ul className="divide-y divide-border">{completed.map(courseRow)}</ul>
      </details>}
      {error && <StorageError />}
    </section>
  )
}
