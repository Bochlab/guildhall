import { useQuery } from "@tanstack/react-query"
import { useEffect, useState } from "react"
import { api } from "@/api/client"
import type { Blueprint, Me, Range } from "@/api/types"
import { Badge, type Tone } from "@/components/ui"
import { timeLeft } from "@/lib/countdown"
import { minute } from "@/lib/format"

const STATE: Record<string, { label: string; tone: Tone }> = {
  launching: { label: "Launching", tone: "warn" },
  queued: { label: "Waiting", tone: "warn" },
  deploying: { label: "Deploying", tone: "warn" },
  snapshotting: { label: "Deploying, saving its start", tone: "warn" },
  deployed: { label: "Deployed", tone: "ok" },
  resetting: { label: "Resetting", tone: "warn" },
  failed: { label: "Failed", tone: "bad" },
  destroying: { label: "Destroying", tone: "dim" },
  "not deployed": { label: "Not deployed", tone: "dim" },
}

/** Time left until Guildhall destroys the Range, ticking each second. */
export function Countdown({ endsAt }: { endsAt: string }) {
  const [now, setNow] = useState(Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [])
  return (
    <span className="text-small text-muted" title={`Destroyed at ${minute(endsAt)}`}>
      <span className="sr-only">Time left: </span>{timeLeft(new Date(endsAt).getTime() - now)}
    </span>
  )
}

/** What a Range is for: its Range Unit and Course, or the person's own. */
export const RangeFor = ({ r }: { r: Range }) => <>{r.course ? [r.unitTitle ?? r.unit, r.courseTitle ?? r.course].join(" · ") : "Your own"}</>

/** One Range in words that no other one has, for a question about it. */
export const rangeName = (r: Range) => `${r.number ? `Range ${r.number}, ` : ""}${r.blueprint}${r.course ? ` for ${r.unitTitle ?? r.unit} in ${r.courseTitle ?? r.course}` : ""}`

/** A waiting Range's place in the Launch Queue; nothing for any other Range. */
export function QueuePlace({ r }: { r: Range }) {
  return r.position ? <span className="text-small text-muted">#{r.position} in the Launch Queue</span> : null
}

export function StateBadge({ state }: { state: string }) {
  const s = STATE[state]
  return <Badge tone={s?.tone ?? "dim"}>{busy(state) && <span className="dot warn animate-pulse" aria-hidden />}{s?.label ?? state}</Badge>
}

export const busy = (state: string) => ["launching", "queued", "deploying", "snapshotting", "resetting"].includes(state)

/** useRankOf finds a Range's Rank from its Approved Blueprint in the list of designs; "" for a Candidate's test deploy. */
export function useRankOf() {
  // Someone whom another LMS launched has no Ranges page.
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const list = useQuery({ queryKey: ["designs"], queryFn: () => api<Blueprint[]>("/api/designs"), enabled: !!me && !me.launched })
  return (r: Range) => list.data?.find((b) => b.name === r.blueprint && b.version === r.blueprintVersion)?.rank ?? ""
}
