import { useMutation } from "@tanstack/react-query"
import { Download } from "lucide-react"
import { bytes } from "@/api/client"
import type { CoursePackage } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { auRule } from "@/lib/review"
import { OutlineLines } from "./Outline"

/** Where a version came from, as a detail: never a column or a second kind of Course. */
export const SOURCE: Record<string, string> = { folder: "Made in Guildhall", import: "Imported cmi5 package" }

const size = (n: number) => (n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(1)} KiB` : `${(n / (1 << 20)).toFixed(1)} MiB`)

const FACTS = "grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-small [&>dd]:min-w-0 [&>dd]:[overflow-wrap:anywhere] [&>dt]:text-muted"

type Manifest = { provenance?: Record<string, string>; dropped?: string[]; left_out?: string[] }

/** The package a version froze, as inert facts: digests, sizes and downloads saved as attachments. */
export function PackageFacts({ p, id, forLMS }: { p: CoursePackage; id: number; forLMS?: string }) {
  const m = (p.manifest ?? {}) as Manifest
  const prov = Object.entries(m.provenance ?? {}).filter(([, v]) => v)
  return (
    <section aria-labelledby="package-title" className="panel mb-4.5">
      <h2 id="package-title" className="section-title mb-2">Package</h2>
      <dl className={FACTS}>
        <dt>Source</dt><dd>{SOURCE[p.source] ?? p.source}</dd>
        {prov.map(([k, v]) => <Fact key={k} label={PROVENANCE[k] ?? k} value={v} />)}
      </dl>
      <details className="mt-2 text-small">
        <summary className="cursor-pointer font-semibold">Fingerprints</summary>
        <dl className={`${FACTS} mt-1.5 [&_code]:break-all`}>
          <dt>Files</dt><dd><code>{p.fingerprint || "none"}</code></dd>
          <dt>Build</dt><dd>revision {p.buildRevision}</dd>
          <dt>cmi5 package</dt><dd>{size(p.zipSize)} <code>{p.zipSha256}</code></dd>
          {p.original && <><dt>cmi5.zip as delivered</dt><dd>{size(p.original.size)} <code>{p.original.sha256}</code></dd></>}
        </dl>
        {(m.dropped ?? []).length > 0 && (
          <p className="mt-2 text-muted">Left out of the package's cmi5.xml (kept in cmi5.zip as delivered): <code>{m.dropped!.join(", ")}</code></p>
        )}
      </details>
      {(m.left_out ?? []).length > 0 && (
        <Note tone="warn" className="mt-2">Files kept with this version but left out of its package: {m.left_out!.join("; ")}</Note>
      )}
      <div className="mt-2.5 flex flex-wrap gap-2">
        <Button asChild size="sm" variant="normal"><a href={`/api/courses/${id}/package/effective`} download><Download aria-hidden /> cmi5 package</a></Button>
        {p.original && <Button asChild size="sm" variant="normal"><a href={`/api/courses/${id}/package/original`} download><Download aria-hidden /> cmi5.zip as delivered</a></Button>}
        {forLMS && <LMSPackage id={id} name={forLMS} what="this version" />}
      </div>
      <p className="mt-2 text-small text-muted">Downloads save the files; nothing from the package runs here. A publisher's AUs first run for learners once it is published.</p>
    </section>
  )
}

/** The release as a package for another cmi5 LMS: its Range Units, which open here. One that has none, or an Exam, says so. */
export function LMSPackage({ id, name, what }: { id: number; name: string; what: string }) {
  const get = useMutation({
    mutationFn: () => bytes(`/api/courses/${id}/export`),
    onSuccess: (b) => {
      const a = Object.assign(document.createElement("a"), { href: URL.createObjectURL(new Blob([b], { type: "application/zip" })), download: name })
      a.click()
      URL.revokeObjectURL(a.href)
    },
  })
  return (
    <>
      <Button size="sm" variant="normal" disabled={get.isPending} onClick={() => get.mutate()}><Download aria-hidden /> For another LMS<span className="sr-only">: {what}</span></Button>
      <span className="basis-full text-small text-muted">The package for another cmi5 LMS has no answers. Its Range Units run here.</span>
      {get.isError && <Note tone="warn" role="alert" className="basis-full">{get.error.message}</Note>}
    </>
  )
}

const PROVENANCE: Record<string, string> = { source: "From", publisher: "Publisher", retrieved: "Retrieved", note: "Note" }

function Fact({ label, value }: { label: string; value: string }) {
  return <><dt>{label}</dt><dd>{value}</dd></>
}

/** The outline Guildhall plays, every title as text. */
export function PackageOutline({ p }: { p: CoursePackage }) {
  return (
    <section aria-labelledby="outline-title" className="mt-5">
      <h2 id="outline-title" className="section-title mb-1.5">Outline</h2>
      <p className="mb-2 text-small text-muted">As Guildhall plays it. A publisher's AUs are reviewed from their source; nothing of theirs runs here.</p>
      <OutlineLines label="Outline" lines={p.outline.map((i) => ({
        key: i.id, kind: i.kind, title: i.title || i.id, depth: i.depth,
        // What counts first, in words and the same percentage as a pass mark; then the rule as written, in mono.
        note: i.kind !== "block" && <span>{auRule(i).words} <span>({auRule(i).mono})</span>{i.title && <code className="block [overflow-wrap:anywhere]">{i.id}</code>}</span>,
      }))} />
    </section>
  )
}
