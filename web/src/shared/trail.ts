import { createContext, useContext, useEffect } from "react"

/** A place above the page, and the way back to it. A state goes with the link, such as whom to focus there. */
export type Step = { name: string; to?: string; state?: unknown }

/** Where the frame around a page takes the names of what the page shows. A page without a frame has only the tab's title. */
export const Trail = createContext<(steps: Step[]) => void>((steps) => { if (steps.length) document.title = `${steps.at(-1)!.name} - Guildhall` })

/** Names what this page shows, outermost first, such as a Course and its unit: the last is the tab's title, and those
 * before it stand in the breadcrumb, the one way back. The breadcrumb begins with the menu's entry the page is under; a
 * first step that leads to another entry takes its place. */
export function useTrail(...steps: (string | Step | undefined)[]) {
  const set = useContext(Trail)
  const key = JSON.stringify(steps.filter(Boolean).map((s) => (typeof s === "string" ? { name: s } : s)))
  useEffect(() => {
    set(JSON.parse(key) as Step[])
    return () => set([])
  }, [set, key])
}
