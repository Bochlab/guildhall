/** How long until a Range's end, as the countdown shows it: hours and minutes, then minutes and seconds in the last hour. */
export function timeLeft(ms: number): string {
  if (ms <= 0) return "ending now"
  const s = Math.floor(ms / 1000)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  return h > 0 ? `${h}h ${m}m` : `${m}m ${s % 60}s`
}
