import { useState } from "react"
import type { Blueprint, LearnCourse } from "@/api/types"
import { themeOf } from "@/lib/theme"

/** The grid that cards stand in. */
export const CARDS = "grid grid-cols-[repeat(auto-fill,minmax(min(17rem,100%),1fr))] gap-4"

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
