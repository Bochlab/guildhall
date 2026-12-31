import { Fragment, lazy, Suspense, useState, type ReactNode } from "react"
import type { Nodes } from "mdast"
import { parse } from "./markdownSyntax"

const Highlight = lazy(() => import("./Highlight"))

type InputProps = {
  value: string
  onChange: (value: string) => void
  label: string
  describedBy?: string
  invalid?: boolean
}

type Mode = "Write" | "Markdown" | "Preview"

const RichInput = lazy(() => import("./ReportWrite").catch(() => ({
  default: ({ fallback }: { fallback: ReactNode }) => fallback,
})))

function MarkdownInput({ value, onChange, label, describedBy, invalid, readOnly }: InputProps & { readOnly?: boolean }) {
  return <textarea className="input block font-mono" rows={8} aria-label={label} aria-describedby={describedBy}
    autoComplete="off" aria-invalid={invalid || undefined} value={value} onChange={(event) => onChange(event.currentTarget.value)} readOnly={readOnly} />
}

function MarkdownFallback(props: InputProps) {
  return (
    <>
      <p role="status" className="text-small text-muted">Write is unavailable. You can edit the Markdown here.</p>
      <MarkdownInput {...props} />
    </>
  )
}

export function ReportEditor({ readOnly, initialMode = "Write", ...input }: InputProps & {
  readOnly?: boolean
  initialMode?: "Write" | "Markdown"
}) {
  const [chosen, setMode] = useState<Mode>(() => readOnly && initialMode === "Write" ? "Preview" : initialMode)
  const [openedWrite, setOpenedWrite] = useState(!readOnly && initialMode === "Write")
  const mode = readOnly && chosen === "Write" ? "Preview" : chosen
  const modes: Mode[] = readOnly ? ["Markdown", "Preview"] : ["Write", "Markdown", "Preview"]

  return (
    <div className="min-w-0 space-y-2">
      <div role="group" aria-label="Editing mode" className="pick w-fit">
        {modes.map((name) => (
          <button key={name} type="button" className="min-h-9 focus-visible:-outline-offset-2"
            aria-pressed={name === mode} onClick={() => {
              setMode(name)
              if (name === "Write") setOpenedWrite(true)
            }}>{name}</button>
        ))}
      </div>
      {!readOnly && openedWrite && (
        <div hidden={mode !== "Write"}>
          <Suspense fallback={<p role="status" className="text-small text-muted">Loading editor…</p>}>
            <RichInput {...input} fallback={<MarkdownFallback {...input} />} />
          </Suspense>
        </div>
      )}
      {mode === "Markdown" && <MarkdownInput {...input} readOnly={readOnly} />}
      {mode === "Preview" && (
        <div role="region" aria-label={`${input.label} preview`} aria-describedby={input.describedBy}>
          <ReportPreview text={input.value} />
        </div>
      )}
    </div>
  )
}

export function ReportPreview({ text }: { text: string }) {
  if (!text.trim()) return <p className="text-small text-muted">Nothing written yet.</p>

  const raw = (node: Nodes) => text.slice(node.position?.start.offset, node.position?.end.offset)
  const children = (nodes: Nodes[]) => nodes.map((node, i) => <Fragment key={i}>{show(node)}</Fragment>)
  function show(node: Nodes): ReactNode {
    // Render a fixed set of elements. Everything outside it stays literal Markdown.
    switch (node.type) {
      case "text": return node.value
      case "paragraph": return <p>{children(node.children)}</p>
      case "heading": {
        const Heading = (["h2", "h3", "h4", "h5", "h6", "h6"] as const)[node.depth - 1]
        return <Heading>{children(node.children)}</Heading>
      }
      case "emphasis": return <em>{children(node.children)}</em>
      case "strong": return <strong>{children(node.children)}</strong>
      case "delete": return <del>{children(node.children)}</del>
      case "inlineCode": return <code>{node.value}</code>
      case "break": return <br />
      case "thematicBreak": return <hr />
      case "blockquote": return <blockquote>{children(node.children)}</blockquote>
      case "code": return node.lang === "diagram" ? <p>{raw(node)}</p> : <pre><code>{node.lang ? <Suspense fallback={node.value}><Highlight source={node.value} language={node.lang.toLowerCase()} /></Suspense> : node.value}</code></pre>
      case "list": return node.ordered ? <ol start={node.start ?? undefined}>{children(node.children)}</ol> : <ul>{children(node.children)}</ul>
      case "listItem": return <li>{node.checked == null ? children(node.children) : raw(node)}</li>
      case "table": {
        const [header, ...rows] = node.children
        return (
          <div className="table-scroll" role="region" tabIndex={0} aria-label={`Scrollable report table, line ${node.position?.start.line}`}>
            <table>
              <thead><tr>{header.children.map((cell, i) => <th key={i} scope="col">{children(cell.children)}</th>)}</tr></thead>
              <tbody>{rows.map((row, i) => <tr key={i}>{row.children.map((cell, j) => <td key={j}>{children(cell.children)}</td>)}</tr>)}</tbody>
            </table>
          </div>
        )
      }
      case "html": return raw(node)
      case "definition": return <p>{raw(node)}</p>
      default: return raw(node)
    }
  }
  let preview: ReactNode
  try { preview = children(parse(text).children) } catch { preview = <p>{text}</p> }
  return <div className="md min-w-0 whitespace-pre-wrap wrap-anywhere">{preview}</div>
}
