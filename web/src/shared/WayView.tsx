import { List, Route } from "lucide-react"
import { lazy, Suspense, useState } from "react"
import { Views } from "@/components/more"
import { Loading } from "@/components/ui"
import { keep, kept } from "@/lib/kept"
import type { Stop } from "./PathMap"

const WAYS = { list: [List, "List"], path: [Route, "Path"] } as const
const PathMap = lazy(() => import("./PathMap"))

/** Whether the way through shows as a list or as a path, which the browser remembers for every Course and Campaign. */
export function useWay() {
  const [path, set] = useState(() => kept("way") === "path")
  const pick = (p: boolean) => { set(p); keep("way", p ? "path" : "list") }
  return [path, <Views all={WAYS} on={path ? "path" : "list"} onPick={(v) => pick(v === "path")} />] as const
}

/** The path itself. What draws it loads with the first one. */
export const Way = (p: { stops: Stop[]; label: string }) => <Suspense fallback={<Loading what="the path" />}><PathMap {...p} /></Suspense>
