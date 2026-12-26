import type { Range } from "@/api/types"
import { duration } from "@/lib/course"
import { busy } from "./RangeState"
import { useNow } from "./now"

/** How far the launch of a Range is, and how long one of its Range design usually takes. Every word is Guildhall's own: the
 * deploy log holds flags and logins. */
export function Coming({ r }: { r: Range }) {
  const p = busy(r.state) ? r.progress : undefined
  const now = useNow(!!p)
  if (!p) return null
  const secs = Math.max(0, Math.round((now - Date.parse(p.began ?? r.createdAt)) / 1000))
  const usual = p.usualSeconds ?? 0
  return (
    <div className="text-small">
      <p role="status">{p.says}, step {p.step} of {p.steps}</p>
      <div className="prog my-1.5" role="progressbar" aria-label="Steps of the launch" aria-valuenow={p.step} aria-valuemin={0} aria-valuemax={p.steps}>
        <i style={{ width: `${(100 * p.step) / p.steps}%` }} />
      </div>
      <p className="text-muted">
        {usual > 0 && `${usually(usual)} `}{Math.floor(secs / 60)} min {secs % 60} s so far{usual > 0 && secs > usual * 1.25 + 60 ? ", so this one is slower" : ""}.
      </p>
    </div>
  )
}

/** How long launches of a Range design take, to the minute. */
export const usualTime = (seconds: number) => `about ${duration(Math.max(1, Math.round(seconds / 60)))}`
const usually = (seconds: number) => `Usually ready in ${usualTime(seconds)}.`
