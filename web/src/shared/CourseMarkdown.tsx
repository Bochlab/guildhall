import { isValidElement, lazy, Suspense, type ReactNode } from "react"
import type { Root } from "mdast"
import Markdown, { defaultUrlTransform, type Components } from "react-markdown"
import remarkGfm from "remark-gfm"
import { CopyButton } from "@/components/more"
import { ToUnit } from "./ToUnit"

const Highlight = lazy(() => import("./Highlight"))
const Diagram = lazy(() => import("./Diagram"))

// Read markers only at the start of a quote. Leave fenced text and the rest of the Markdown alone.
function callouts() {
  return (tree: Root) => {
    for (const block of tree.children) {
      if (block.type !== "blockquote") continue
      const first = block.children[0]
      if (first?.type !== "paragraph") continue
      const text = first.children[0]
      if (text?.type !== "text") continue
      const marker = /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:\n|$)/i.exec(text.value)
      if (!marker) continue
      const kind = marker[1].toLowerCase()
      block.data = { hProperties: { className: ["callout", kind] } }
      text.value = " " + text.value.slice(marker[0].length)
      first.children.unshift({
        type: "strong", children: [{ type: "text", value: marker[1][0].toUpperCase() + kind.slice(1) }],
      })
    }
  }
}

type El = { type: string; tagName?: string; value?: string; properties?: Record<string, unknown>; children?: El[] }
const wordsOf = (n: El): string => n.value ?? n.children?.map(wordsOf).join("") ?? ""
const inside = (n: El, tag: string): El[] => (n.children ?? []).flatMap((c) => (c.tagName === tag ? [c] : inside(c, tag)))

/** Each cell of a table with three columns or more knows its heading: on a phone such a table is a card for each row. */
function headings() {
  return (tree: El) => {
    for (const table of inside(tree, "table")) {
      const heads = inside(table, "th").map(wordsOf)
      if (heads.length < 3) continue
      table.properties = { ...table.properties, className: ["wide"] }
      for (const row of inside(table, "tr")) inside(row, "td").forEach((td, i) => { td.properties = { ...td.properties, "data-label": heads[i] } })
    }
  }
}

function highlight(source: string, language: string) {
  if (!language || language === "text") return source
  return <Suspense fallback={source}><Highlight source={source} language={language} /></Suspense>
}

function consoleSession(source: string) {
  const prompt = /^\$ /m.test(source) ? "$ " : "# "
  const lines = source.split("\n")
  const commands: string[] = []
  const body: ReactNode[] = []
  for (let i = 0; i < lines.length; i++) {
    if (i) body.push("\n")
    const line = lines[i]
    if (!line.startsWith(prompt) || line.length === prompt.length) {
      body.push(line)
      continue
    }
    let command = line.slice(prompt.length)
    // Only an odd number of trailing backslashes escapes the newline.
    while (i + 1 < lines.length && (lines[i].match(/\\+$/)?.[0].length ?? 0) % 2 === 1) {
      command += "\n" + lines[++i]
    }
    commands.push(command)
    body.push(<span key={i} className="command"><span className="prompt">{prompt}</span>{highlight(command, "bash")}</span>)
  }
  return { body, commands }
}

const CodeBlock: Components["pre"] = ({ node, children }) => {
  const code = node?.children[0]
  if (code?.type !== "element" || code.children[0]?.type !== "text") return <pre tabIndex={0}>{children}</pre>
  const source = code.children[0].value.replace(/\n$/, "")
  const language = String(code.properties.className ?? "").replace(/^language-/, "").toLowerCase()
  if (language === "diagram") return <Suspense fallback={<pre tabIndex={0}>{source}</pre>}><Diagram source={source} /></Suspense>
  const session = language === "console" || language === "shell-session"
  const { body, commands } = session ? consoleSession(source) : { body: highlight(source, language), commands: [] }
  return (
    <div className="example">
      <div className="flex flex-wrap items-center justify-between gap-1 border-b px-3 py-1.5">
        <span className="min-w-0 font-mono text-small text-accent uppercase">{language || "Text"}</span>
        {commands.length ? <CopyButton text={commands.join("\n")} label="Copy commands" /> : <CopyButton text={source} />}
      </div>
      <pre tabIndex={0}><code>{body}</code></pre>
    </div>
  )
}

/** The key in a link to a unit. One that is not encoded as an address is taken as written. */
function unitKey(href: string) {
  try { return decodeURIComponent(href.slice(1)) } catch { return href.slice(1) }
}

/** Where the browser gets an image of the page at path: from files, the folder of its Course. "" is an image that is not shown. */
export function imageUrl(files: string, path: string, url: string) {
  try {
    const u = new URL(url, `http://course/${path}`)
    return u.host === "course" ? files + u.pathname : ""
  } catch {
    return "" // the browser cannot parse it
  }
}

/**
 * One Markdown file of a Course version, rendered with raw HTML shown as text. An image is
 * served from the copy stored at Submit (or, in a staff Preview, files: the Preview's snapshot), by its path in the
 * Course folder; anything else is not shown.
 */
export function CourseMarkdown({ courseId, files, path, text }: { courseId: number; files?: string; path: string; text: string }) {
  return (
    <div className="md">
      <Markdown
        remarkPlugins={[remarkGfm, callouts]} rehypePlugins={[headings]}
        urlTransform={(url, key) => key === "src" ? imageUrl(files ?? `/api/courses/${courseId}/files`, path, url) : defaultUrlTransform(url)}
        // A page's headings sit under the drawer's own, so they start at h4.
        components={{
          h1: "h4", h2: "h5", h3: "h6", h4: "h6", h5: "h6",
          // The notes at the foot of a page have links of their own; any other # is a unit of the Course.
          a: ({ node: _, ...rest }) => rest.href?.startsWith("#user-content-") ? <a {...rest} /> : rest.href?.startsWith("#") ? <ToUnit unit={unitKey(rest.href)}>{rest.children}</ToUnit> : <a {...rest} target="_blank" rel="noreferrer" />,
          p: ({ children }) => {
            const diagram = isValidElement<{ src?: string }>(children) && children.type === "img" && children.props.src
            return <p>{diagram
              ? <a href={diagram} target="_blank" rel="noreferrer" title="Open full size">{children}</a>
              : children}</p>
          },
          pre: CodeBlock,
          table: ({ children, className }) => <div className="table-scroll" role="region" aria-label="Scrollable table" tabIndex={0}><table className={className}>{children}</table></div>,
          input: ({ checked }) => <input type="checkbox" disabled checked={checked} aria-label={checked ? "Done" : "To do"} />,
        }}
      >
        {text}
      </Markdown>
    </div>
  )
}
