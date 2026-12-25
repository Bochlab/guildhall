import { lazy, Suspense } from "react"
import { Loading } from "@/components/ui"
import type { Offer, Schema } from "./schema"

const CodeMirror = lazy(() => import("./CodeMirror"))

/** What the text of a range config is checked and completed by. */
export type RangeText = { schema?: Schema; /** the templates it may name, and what to say of each */ templates: Offer[] }

export type CodeProps = {
  label: string; value: string; /** without it the text can only be read */ set?: (v: string) => void
  /** goes there, and picks the line */ line?: number
  /** the lines of what is open beside it. They come into sight whenever spot is another one. */ show?: { spot: string; lines?: [number, number] }
  /** lines with a comment */ marks?: number[]
  range?: RangeText; /** long lines go on below */ wrap?: boolean; className?: string
}

/** A text file as it is, with line numbers. Tab leaves it, as it leaves any other field. */
export function CodeArea({ className = "h-[62dvh]", ...p }: CodeProps) {
  return <div className={className}><Suspense fallback={<Loading what="the text" />}><CodeMirror {...p} /></Suspense></div>
}
