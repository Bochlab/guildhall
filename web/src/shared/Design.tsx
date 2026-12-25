import { Cpu, MemoryStick, Server } from "lucide-react"
import { type ReactNode, useState } from "react"
import type { Blueprint, Dependency, LearnCourse } from "@/api/types"
import { RankGem } from "@/components/ui"
import { themeOf } from "@/lib/theme"
import { Link } from "react-router"

/** The grid that cards stand in. */
export const CARDS = "grid grid-cols-[repeat(auto-fill,minmax(min(17rem,100%),1fr))] gap-4"

// ORIGIN names where a Dependency comes from.
export const ORIGIN: Record<string, string> = { folder: "The Forge", guildhall: "Guildhall", galaxy: "Ansible Galaxy", ludus: "built into Ludus" }

/** A Blueprint as a card that opens its drawer, or its page at to. */
export function BlueprintCard({ b, open, onOpen, to, children }: { b: Blueprint; open?: boolean; onOpen?: () => void; to?: string; children?: ReactNode }) {
  const theme = themeOf(b)
  const look = `bp ${open ? "on" : ""}`
  const body = (
    <>
      <BlueprintArt b={b} />
      <div className="flex flex-1 flex-col gap-2 px-3.5 pt-3 pb-3.5">
        <div className="flex items-center gap-2">
          <RankGem rank={b.rank} decorative />
          <h2 className="text-lead">{b.name}</h2>
        </div>
        <p className="line-clamp-2 text-small text-muted" title={b.description}>{b.description}</p>
        <Resources b={b} />
        {/* The banner already says its category. */}
        <Tags tags={b.tags.filter((t) => t.toLowerCase() !== theme.label.toLowerCase())} />
        <div className="mt-auto flex flex-wrap items-center gap-x-2 gap-y-1.5 pt-1.5">
          {children}
          <span className="ml-auto text-small text-muted">v{b.version}</span>
        </div>
      </div>
      <span className="sr-only">{b.rank && `, Rank ${b.rank}`}, {theme.label}</span>
    </>
  )
  return (
    <li data-key={b.slug}>
      {to ? <Link to={to} className={look}>{body}</Link> : <button type="button" onClick={onOpen} aria-haspopup="dialog" className={look}>{body}</button>}
    </li>
  )
}

/** A Blueprint's banner over its hue: pixel art for its kind of lab, with the category; src is other art in its place, such as a Course's own banner. */
export function BlueprintArt({ b, src, className = "" }: { b: Blueprint; src?: string; className?: string }) {
  const theme = themeOf(b)
  const [failed, setFailed] = useState(false)
  return (
    <div className={`art flex-none hue-${theme.hue} ${className}`} aria-hidden>
      {!failed && <img src={src ?? (b.banner ? `/api/blueprints/${b.id}/banner` : theme.banner)} alt="" onError={() => setFailed(true)} />}
      <span className="cat">{theme.label}</span>
    </div>
  )
}

/** The picture of a Course: its own, else that of the first Range it launches, else one for all. */
export function CourseArt({ c, className = "" }: { c?: LearnCourse; className?: string }) {
  const first = c?.units.find((u) => u.blueprint)?.blueprint
  const banner = c?.banner ? `/api/courses/${c.id}/files/banner.png` : undefined
  return first ? <BlueprintArt b={first} src={banner} className={className} />
    : <div className={`art hue-gray flex-none ${className}`} aria-hidden><img src={banner ?? "/art/banner-generic.png"} alt="" /></div>
}

export function Resources({ b }: { b: Blueprint }) {
  return (
    <div className="flex flex-wrap gap-x-3 gap-y-1 text-small text-muted">
      <span className="inline-flex items-center gap-1"><Server className="size-3.5" aria-hidden />{b.vms.length} VMs</span>
      <span className="inline-flex items-center gap-1"><Cpu className="size-3.5" aria-hidden />{b.cpus} CPU</span>
      <span className="inline-flex items-center gap-1"><MemoryStick className="size-3.5" aria-hidden />{b.ramGB} GB</span>
    </div>
  )
}

export function Tags({ tags }: { tags: string[] }) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {tags.map((t) => <span key={t} className="rounded border bg-control px-1.5 text-small text-muted">{t}</span>)}
    </div>
  )
}

/** What installing a Dependency replaces on the Ludus server, for the confirmation. */
export function replaces(d: Dependency) {
  return d.affects.length > 0 ? d.affects.join(", ") : "a copy already on the Ludus server that no live Range design here uses; Ranges made outside Guildhall may"
}
