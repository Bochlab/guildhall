import { Panel, useReactFlow, type Viewport } from "@xyflow/react"
import { Maximize, ZoomIn, ZoomOut } from "lucide-react"
import { Button } from "@/components/ui"

/** Nearer, farther, and all of it again. With a wheel it takes Ctrl, so that the page still scrolls past the drawing. */
export function Zoom({ start }: { start: Viewport }) {
  const flow = useReactFlow(), quick = { duration: 200 }
  return (
    <Panel position="top-right" className="flex gap-1.5">
      <Button type="button" variant="normal" size="icon-sm" title="Zoom in" onClick={() => void flow.zoomIn(quick)}><ZoomIn aria-hidden /><span className="sr-only">Zoom in</span></Button>
      <Button type="button" variant="normal" size="icon-sm" title="Zoom out" onClick={() => void flow.zoomOut(quick)}><ZoomOut aria-hidden /><span className="sr-only">Zoom out</span></Button>
      <Button type="button" variant="normal" size="icon-sm" title="Show it as it was" onClick={() => void flow.setViewport(start, quick)}><Maximize aria-hidden /><span className="sr-only">Show it as it was</span></Button>
    </Panel>
  )
}
