import { ArrowRight, Bookmark, BookmarkCheck, Route } from "lucide-react"
import { useState, useSyncExternalStore } from "react"
import { Link } from "react-router"
import type { HomeCourse } from "@/api/types"
import { Button, EmptyState } from "@/components/ui"
import { courseHref, STANDING } from "@/lib/course"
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
  const key = `guildhall-saved-${person}`
  const read = () => {
    try { return person ? localStorage.getItem(key) ?? "" : "" }
    catch { return null }
  }
  const ids = useSyncExternalStore(subscribe, read)
  const [error, setError] = useState(false)
  function toggle(id: number | string) {
    const raw = read()
    if (!person || raw === null) return
    const current = new Set(raw.split(",").filter(Boolean))
    if (!current.delete(String(id))) current.add(String(id))
    const next = [...current].join(",")
    try { localStorage.setItem(key, next) } catch { setError(true); return }
    setError(read() !== next)
    window.dispatchEvent(new Event("guildhall-saved"))
  }
  const selected = new Set((ids ?? "").split(",").filter(Boolean))
  return { ids: [...selected], blocked: ids === null, ready: !!person && ids !== null, saved: (id: number | string) => selected.has(String(id)), toggle, error: error || ids === null }
}

export function StorageError() {
  return <p className="text-small" role="alert">This browser couldn’t access saved items. Allow site storage and try again.</p>
}

export function SaveCourse({ id, bookmarks }: { id: number; bookmarks: ReturnType<typeof useSaved> }) {
  const { ready, saved, toggle, error } = bookmarks
  const active = saved(id)
  return <>
    <Button variant="normal" disabled={!ready} onClick={() => toggle(id)}>
      {active ? <><BookmarkCheck aria-hidden />Remove from saved</> : <><Bookmark aria-hidden />Save for later</>}
    </Button>
    <p className="basis-full text-small text-muted" role="status">
      {active ? <>Saved to <Link className="underline" to="/learning/saved">Portfolio · Saved</Link> in this browser. Saving leaves progress unchanged.</> :
        "Save a preview to your Portfolio on this browser. Start Course records your progress."}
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

export function Saved({ courses = [], current, compact = false }: { courses?: HomeCourse[]; current?: number; compact?: boolean }) {
  const me = useMe()
  const { ids, toggle, blocked, error } = useSaved()
  const versions = new Map(courses.map(c => [String(c.id), c]))
  const paths = new Map(studyPaths(courses).map(p => [p.key, p]))
  const items = ids.map(id => {
    const c = versions.get(id)
    const path = paths.get(id)
    if (c) return { id: c.id, title: c.title, href: `${courseHref(c.slug)}?saved=${c.id}`, kind: "Preview",
      detail: `Saved Course · v${c.version} · ${STANDING[c.status]?.[0] ?? c.status}` }
    if (path) return { id, title: path.title, href: `/campaigns/explore/${id}`, kind: "Open Path",
      detail: `Saved path · ${path.courses.filter(c => c.status === "passed").length} of ${path.courses.length} Courses done` }
    return { id, title: id.includes("-") ? "Unavailable Path" : "Unavailable Course", href: "", kind: "",
      detail: "The release or its steps changed, or you no longer have access. Browse again to save a current version." }
  })
  const shown = compact ? items.filter(i => i.href && i.id !== current).slice(-1) : items
  const completed = compact ? courses.filter(c => c.status === "passed") : []
  if (compact && !shown.length && !completed.length) return null
  return <div className={compact ? "home-box" : undefined} role={compact ? "region" : undefined} aria-label={compact ? "Saved and completed" : undefined}>
    {compact && <h2 className="section-title mb-2"><Link to={shown.length ? "/learning/saved" : "/learning/results"}>{shown.length ? "Saved" : "Progress"}</Link></h2>}
    {!compact && shown.length > 0 && <p className="mb-3 text-small text-muted [overflow-wrap:anywhere]">Saved for {me?.email} on this browser. Removing a bookmark keeps your progress.</p>}
    {error && <StorageError />}
    {!compact && !blocked && !shown.length && <EmptyState small title="Nothing saved yet">
      Bookmark a preview in this browser from <Link className="underline" to="/courses">Courses</Link> or <Link className="underline" to="/campaigns">Paths</Link>.
    </EmptyState>}
    <ul className="divide-y divide-border">{shown.map(item => <li key={item.id} className="flex items-center gap-2">
      {item.href ? <Link className="home-learning-link" to={item.href}>
        <span><span className="block text-small text-muted">{item.detail}</span><strong>{item.title}</strong></span>
        <span className="home-open-path text-small font-semibold">{item.kind === "Open Path" ? <Route className="size-4" aria-hidden /> : <ArrowRight className="size-4" aria-hidden />}{item.kind}</span>
      </Link> : <div className="flex-1 py-3"><strong>{item.title}</strong><p className="text-small text-muted">{item.detail}</p></div>}
      <RemoveSaved id={item.id} title={item.title} toggle={toggle} />
    </li>)}</ul>
    {completed.length > 0 && <details>
      <summary className="py-2 text-small font-semibold text-muted">Completed ({completed.length})</summary>
      <Link className="home-learning-link" to={courseHref(completed[0].slug, completed[0].style)}>Review {completed[0].title}</Link>
      <Link className="text-accent underline" to="/learning/results">All results</Link>
    </details>}
  </div>
}
