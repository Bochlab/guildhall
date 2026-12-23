/** A person's Level from their XP: the larger of 1 and the whole part of the square root of XP / 100. Never stored. */
export const levelOf = (xp: number) => Math.max(1, Math.floor(Math.sqrt(xp / 100)))

/** How far xp is through its Level, in percent, and the XP the next Level starts at. */
export function levelProgress(xp: number) {
  const l = levelOf(xp)
  const start = l === 1 ? 0 : 100 * l * l
  const next = 100 * (l + 1) * (l + 1)
  return { level: l, next, pct: Math.min(100, ((xp - start) / (next - start)) * 100) }
}
