import { type ReactNode, useState } from "react"
import type { Blueprint, CourseRow, LearnCourse, RoleBrief } from "@/api/types"
import { themeForTags, themeOf, themeOfQualification } from "@/lib/theme"

/** The grid that cards stand in. */
export const CARDS = "grid grid-cols-[repeat(auto-fill,minmax(min(17rem,100%),1fr))] gap-4"
/** The same for cards that say little, so that more of them stand in a row. */
export const SMALL_CARDS = "grid grid-cols-[repeat(auto-fill,minmax(min(14rem,100%),1fr))] gap-3.5"

/** And for the few that come first, such as what is live now. */
export const WIDE_CARDS = "grid grid-cols-[repeat(auto-fill,minmax(min(26rem,100%),1fr))] gap-4"

/** The picture over a qualification, with what it is listed under. */
export function QualificationArt({ q, under }: { q: Pick<RoleBrief, "name" | "category" | "kind">; under: string }) {
  const theme = themeOfQualification(q)
  return <div className={`art small flex-none hue-${theme.hue}`}><img src={theme.banner} alt="" /><span className="cat max-w-full truncate" title={under}>{under}</span></div>
}

/** A Blueprint's banner over its hue: pixel art for its kind of lab, with the category; src is other art in its place, such as a Course's own banner. */
export function BlueprintArt({ b, src, className = "", category }: { b: Pick<Blueprint, "id" | "banner" | "tags"> & { vms: { template: string }[] }; src?: string; className?: string; category?: string }) {
  const theme = themeOf(b)
  const [failed, setFailed] = useState(false)
  return (
    <div className={`art flex-none hue-${theme.hue} ${className}`} aria-hidden={category ? undefined : true}>
      {!failed && <img src={src ?? (b.banner ? `/api/blueprints/${b.id}/banner` : theme.banner)} alt="" onError={() => setFailed(true)} />}
      <span className="cat">{category ?? theme.label}</span>
    </div>
  )
}

/** The picture of a Course: its own, else that of the first Range it launches, else one for all. */
export function CourseArt({ c, src, className = "", showCourseTag = false }: { c?: LearnCourse; src?: string; className?: string; showCourseTag?: boolean }) {
  return <Cover design={c?.units.find((u) => u.blueprint)?.blueprint} src={src ?? (c?.banner ? ownBanner(c.id) : undefined)} className={className} category={showCourseTag && c?.tags ? themeForTags(c.tags)?.label : undefined} />
}

/** The same for a Course in the lists of Teach and the Forge. */
export const CourseRowArt = ({ r }: { r: CourseRow }) => <Cover design={r.design} src={r.banner ? ownBanner(r.shown.id) : undefined} category={themeForTags(r.tags)?.label} />

const ownBanner = (course: number) => `/api/courses/${course}/files/banner.png`

function Cover({ design, src: banner, className = "", category }: { design?: Parameters<typeof BlueprintArt>[0]["b"]; src?: string; className?: string; category?: string }) {
  return design ? <BlueprintArt b={design} src={banner} className={className} category={category} />
    : <div className={`art hue-gray flex-none ${className}`} aria-hidden={category ? undefined : true}>
      <img src={banner ?? "/art/banner-generic.png"} alt="" />
      {category && <span className="cat">{category}</span>}
    </div>
}

/** A picture that heads a page or a list, with the words that lead it. Without the picture the words stay. */
export function Hero({ src, className = "", children }: { src: string; className?: string; children: ReactNode }) {
  const [failed, setFailed] = useState("")
  return (
    <div className={`hero ${className}`}>
      {failed !== src && <img src={src} alt="" onError={() => setFailed(src)} />}
      <div className="grid gap-2.5 [overflow-wrap:anywhere]">{children}</div>
    </div>
  )
}

/** The picture of a Simulation: that of its Range design where it has one of its own, else one for its kind, which tells
 * nothing about what is inside before it starts. */
export const runArt = (s: { banner?: number; style?: string }) => (s.banner ? `/api/blueprints/${s.banner}/banner` : `/art/banner-${s.style === "ctf" ? "red" : s.style === "course" ? "blue" : "network"}.png`)
