import { useId } from "react"
import { drawDiagram, readDiagram } from "./diagramLayout"

/** A diagram written as text in a page, drawn as a still picture; whoever cannot see it, or its small print, reads the
 * same as text below it. */
export default function Diagram({ source, label = "Scrollable diagram" }: { source: string; label?: string }) {
  const id = useId(), read = readDiagram(source)
  if (!read) return <pre tabIndex={0}><code>{source}</code></pre>
  // The reader needs no room for the editor's connection handles.
  const d = drawDiagram(read, 16), name = (i: number) => read.boxes[i].name
  const alone = read.boxes.filter((_, i) => !read.links.some((l) => l.from === i || l.to === i))
  return (
    <figure className="diagram">
      <div role="region" aria-label={label} tabIndex={0} className="overflow-x-auto px-1 py-3 sm:px-3">
        <svg viewBox={`0 0 ${d.width} ${d.height}`} role="img" aria-labelledby={id} className="mx-auto block" style={{ width: `${d.width / 16}rem` }}>
          {d.lines.map((l, i) => (
            <g key={i}>
              <path d={l.path} fill="none" stroke="var(--border)" strokeWidth="1.5" />
              {l.head && <path d={`M${l.head.x} ${l.head.y}l-5 ${l.head.up ? 9 : -9}h10z`} fill="var(--border)" />}
            </g>
          ))}
          {d.lines.map((l, i) => l.label && (
            <g key={i}>
              <rect x={l.label.x - l.label.w / 2} y={l.label.y - 10} width={l.label.w} height="20" fill="var(--control)" />
              <text x={l.label.x} y={l.label.y + 4} textAnchor="middle" fontSize="12" fill="var(--muted)">{l.label.text}</text>
            </g>
          ))}
          {d.boxes.map((b) => (
            <g key={b.name}>
              <rect x={b.x} y={b.y} width={b.w} height={b.h} rx="6" fill="var(--panel)" stroke="var(--border)" strokeWidth="1.5" />
              <text x={b.x + b.w / 2} y={b.y + b.h / 2 + (b.detail ? -4 : 5)} textAnchor="middle" fontSize="14" fontWeight="600" fill="var(--ink)">{b.name}</text>
              {b.detail && <text x={b.x + b.w / 2} y={b.y + b.h / 2 + 14} textAnchor="middle" fontSize="12" fill="var(--muted)">{b.detail}</text>}
            </g>
          ))}
        </svg>
      </div>
      <figcaption id={id}>{read.alt}</figcaption>
      <details>
        <summary>This diagram as text</summary>
        <ul>
          {read.links.map((l, i) => <li key={i}>{name(l.from)} {l.arrow ? "to" : "and"} {name(l.to)}{l.label && ": " + l.label}</li>)}
          {alone.map((b) => <li key={b.name}>{b.name}, on its own</li>)}
          {read.boxes.filter((b) => b.detail).map((b) => <li key={"detail " + b.name}>{b.name} is {b.detail}</li>)}
        </ul>
      </details>
    </figure>
  )
}
