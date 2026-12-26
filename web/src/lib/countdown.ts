import type { Range, Usage } from "@/api/types"

/** How long until a Range's end, as the countdown shows it: hours and minutes, then minutes and seconds in the last hour. */
export function timeLeft(ms: number): string {
  if (ms <= 0) return "ending now"
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return h > 0 ? `${h}h ${m}m` : `${m}m ${s % 60}s`
}

/** Whether its owner may extend r now: the first time whenever they like, and again each time it is in its last hour. */
export const mayExtend = (r: Pick<Range, "extended" | "warning">, usage?: Pick<Usage, "rangeExtension">) => !!usage?.rangeExtension && (!r.extended || r.warning)
