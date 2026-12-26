import { Handle, type HandleProps, Position } from "@xyflow/react"
import { ArrowUpRight } from "lucide-react"

// Where the lines of a map hold on. A line ends at the box itself: a dot there would lie on the arrow's head, which is what
// says where it goes. So a box that lines can be drawn from has one grip, away from the lines, and takes a line anywhere.

/** An end of a line, on the edge of a box. Nobody sees it. */
export const End = (p: Pick<HandleProps, "id" | "position"> & { style?: object }) => <Handle type="source" isConnectable={false} className="map-end" {...p} />

/** The one place of a box to draw a line from, with the whole box to draw it to. className says where the grip is. */
export const Draw = ({ className }: { className: string }) => (
  <>
    <Handle id="to" type="source" position={Position.Top} isConnectableStart={false} className="map-whole" />
    <Handle id="from" type="source" position={Position.Right} isConnectableEnd={false} title="Draw a line from here" className={"map-grip " + className}><ArrowUpRight aria-hidden /></Handle>
  </>
)
