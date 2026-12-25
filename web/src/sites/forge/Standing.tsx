import { Archive, CircleCheck, FlaskConical, Hourglass, type LucideIcon, PencilLine } from "lucide-react"
import type { Project } from "@/api/types"
import { Badge, type Tone } from "@/components/ui"
import { type State, STATES, statesOf } from "@/lib/forge"

const LOOK: Record<State, [LucideIcon, Tone]> = {
  draft: [PencilLine, "dim"], testing: [FlaskConical, "info"], review: [Hourglass, "warn"], approved: [Hourglass, "warn"],
  published: [CircleCheck, "ok"], changes: [PencilLine, "warn"], retired: [Archive, "dim"],
}

/** Where a project stands, in words and with a sign of its own: never by color alone. under: the title it stands under,
 * which is not said again. */
export const Standing = ({ p, under }: { p: Project; under?: string }) => statesOf(p).filter((s) => STATES[s] !== under).map((s) => {
  const [Icon, tone] = LOOK[s]
  return <Badge key={s} tone={tone}><Icon aria-hidden /> {STATES[s]}</Badge>
})
