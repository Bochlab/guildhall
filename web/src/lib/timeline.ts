/** What following a link to the Timeline event key does, given the keys loaded so far, whether older pages are left
 * and whether the last page asked for failed: show the event once it is loaded, stop on a failed page (it is asked
 * again only by hand), load the next page while it may be on one, or say it is not on this Timeline. */
export function linkStep(key: string, loaded: Iterable<string>, older: boolean, failed = false): "show" | "stop" | "load" | "absent" {
  for (const k of loaded) if (k === key) return "show"
  if (failed) return "stop"
  return older ? "load" : "absent"
}

/** seconds as staff read a session's length: "40 s", "3 min 20 s". */
export const lasted = (s: number) => (s < 60 ? `${s} s` : `${Math.floor(s / 60)} min${s % 60 ? ` ${s % 60} s` : ""}`)

/** An xAPI duration (ISO 8601, such as PT1M30.5S) as lasted says it, or as written when it is not one. */
export function isoLasted(d: string) {
  const m = /^PT(?:(\d+(?:\.\d+)?)H)?(?:(\d+(?:\.\d+)?)M)?(?:(\d+(?:\.\d+)?)S)?$/.exec(d)
  if (!m || d === "PT") return d
  return lasted(Math.round(Number(m[1] ?? 0) * 3600 + Number(m[2] ?? 0) * 60 + Number(m[3] ?? 0)))
}
