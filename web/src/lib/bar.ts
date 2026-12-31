/** What a bar says: done counts toward something finished, load is something used up, where more is worse, and steps and xp
 * only say that something moves. */
export type BarKind = "done" | "load" | "steps" | "xp"

/** The color of a bar, by how full it is. The number beside it says the same in words. */
export function barTone(kind: BarKind, value: number, max: number): "red" | "gold" | "green" | undefined {
  if (kind === "steps" || kind === "xp") return undefined
  const part = max > 0 ? value / max : 0
  const at = part < 0.4 ? 0 : part < 0.9 ? 1 : 2
  return (["red", "gold", "green"] as const)[kind === "done" ? at : 2 - at]
}
