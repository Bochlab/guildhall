import { lazy, Suspense } from "react"
import { Loading } from "@/components/ui"
import type { MapProps } from "./RangeMap"

const RangeMap = lazy(() => import("./RangeMap"))

/** The network of a Range design or a Range. What draws it loads with the first one. */
export const NetworkMap = (p: MapProps) => <Suspense fallback={<Loading what="the map" />}><RangeMap {...p} /></Suspense>
