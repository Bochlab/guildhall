import { ArrowRight, ChevronDown } from "lucide-react"
import { useId, useState } from "react"
import { Link } from "react-router"
import type { LearnCourse } from "@/api/types"
import { Button, Loading } from "@/components/ui"
import { duration, KIND_WORD, outlineUnits, plural, rangeUnits, unitHref } from "@/lib/course"
import { CourseArt } from "@/shared/Art"

/** The detail below the map or inside the currently expanded Course. */
export function CampaignCurrent({ c, title, to, loading, compact }: {
  c?: LearnCourse; title: string; to?: string; loading?: boolean; compact?: boolean
}) {
  const [expanded, setExpanded] = useState(false)
  const preview = useId()
  const units = c ? outlineUnits(c.units) : []
  const next = to ? c?.next : undefined
  const index = units.findIndex((u) => next && u.key === next.unit)

  return <>
    <div className="campaign-next">
      {compact && c && <CourseArt c={c} className="campaign-thumbnail" />}
      <div className="campaign-next-copy">
        {loading ? <Loading what="the next lesson" /> : next ? <>
          <span className="text-small text-accent">Up next{index >= 0 && ` · Unit ${index + 1}`}</span>
          <b>{next.title}</b>
        </> : compact ? <b>{title}</b> : null}
        {compact && c && <CampaignFacts c={c} />}
      </div>
      <div className="campaign-next-actions">
        {to && <Button asChild size="sm" variant={next ? "plain" : "normal"}>
          <Link to={to}>Course overview<span className="sr-only"> {title}</span>{!next && <ArrowRight aria-hidden />}</Link>
        </Button>}
        {units.length > 0 && <button type="button" className="campaign-units-button text-small" aria-expanded={expanded} aria-controls={preview} onClick={() => setExpanded(!expanded)}>
          {units.length === 1 ? "1 Unit" : `All ${units.length} Units`} <ChevronDown className="size-3.5" aria-hidden />
        </button>}
        {c && next && <Button asChild size="sm" variant="normal"><Link to={unitHref(c, next)}>Open {next.kind === "page" ? "lesson" : KIND_WORD[next.kind] ?? "Unit"} <ArrowRight aria-hidden /></Link></Button>}
      </div>
    </div>
    {units.length > 0 && <ol id={preview} className="campaign-units" aria-label={`Units in ${title}`} hidden={!expanded}>
      {units.map((u, i) => <li key={u.key ?? i} aria-current={i === index ? "step" : undefined}>
        <span>{u.title}</span>
        <span className="text-small text-muted">{KIND_WORD[u.kind] ?? "Unit"}{u.moveOn === "NotApplicable" && " · Optional"}{i === index && " · Up next"}</span>
      </li>)}
    </ol>}
  </>
}

export function CampaignFacts({ c }: { c: LearnCourse }) {
  const units = outlineUnits(c.units)
  const ranges = rangeUnits(units)
  return <span className="campaign-facts text-small">
    {units.length > 0 && <span>{plural(units.length, "Unit")} total</span>}
    {c.minutes > 0 && <span>about {duration(c.minutes)} hands-on</span>}
    {["Required", "Optional"].map((label) => {
      const group = ranges.filter((u) => (u.moveOn === "NotApplicable") === (label === "Optional"))
      const labs = [...new Set(group.flatMap((u) => u.blueprint ? [u.blueprint.name] : []))]
      return group.length > 0 && <span key={label}>{plural(group.length, label.toLowerCase() + " Range Unit")}{labs.length > 0 && ` (${labs.join(", ")})`}</span>
    })}
  </span>
}
