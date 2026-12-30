import { lazy, Suspense, useState } from "react"
import type { ContentFile } from "@/api/types"
import { CopyButton } from "@/components/more"

const Highlight = lazy(() => import("@/shared/Highlight"))
const languages: Record<string, string> = { hcl: "hcl", yml: "yaml", yaml: "yaml", json: "json", sh: "bash", bash: "bash", ps1: "powershell", py: "python" }
const sections: Record<string, string> = {
  tasks: "Steps to run", defaults: "Default settings", vars: "Variables", handlers: "Triggered steps",
  meta: "Role information and dependencies", templates: "File templates",
}

export function ReviewFiles({ files }: { files: ContentFile[] }) {
  return <ul className="grid min-w-0 gap-2" aria-label="Files">
    {files.map(f => <File key={f.path} file={f} />)}
  </ul>
}

function File({ file: f }: { file: ContentFile }) {
  const [open, setOpen] = useState(false)
  const ext = f.path.split(".").pop()?.toLowerCase() ?? ""
  const language = Object.hasOwn(languages, ext) ? languages[ext] : undefined
  const folder = f.path.split("/")[0]
  const hint = ext === "hcl" ? "Image build instructions" : Object.hasOwn(sections, folder) ? sections[folder] : undefined
  return <li className="min-w-0">
    <details className="rounded-md border bg-control" onToggle={e => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer px-3 py-2 [overflow-wrap:anywhere]">
        <span className="font-mono text-small">{f.path}</span>
        {hint && <span className="block pl-4 text-small text-muted">{hint}</span>}
      </summary>
      {open && (f.binary
        ? <p className="px-3 pb-2 text-small text-muted">Binary file, {f.size} bytes.</p>
        : <>
          <div className="flex items-center justify-between border-t px-3 py-1.5 text-small text-muted">
            <span>{ext === "hcl" ? "Packer HCL" : language?.toUpperCase() ?? "Text"} · {f.size.toLocaleString()} bytes</span>
            <CopyButton text={f.text} label="Copy file" />
          </div>
          <pre role="region" aria-label={f.path} tabIndex={0} className="source-code max-h-96 overflow-auto border-t p-3 font-mono text-small leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere]">
            {language && f.size <= 256 * 1024
              ? <Suspense fallback={f.text}><Highlight source={f.text} language={language} /></Suspense>
              : f.text}
          </pre>
        </>)}
    </details>
  </li>
}
