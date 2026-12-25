import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Eye, FlaskConical, Play, Power, RotateCcw } from "lucide-react"
import { useRef, useState } from "react"
import { Link, Navigate, useNavigate, useParams, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Preview } from "@/api/types"
import { Badge, Button, Note, PageHeader } from "@/components/ui"
import { KIND_WORD } from "@/lib/course"
import { minute } from "@/lib/format"
import { MOVE_ON } from "@/lib/review"
import { OutlineRow } from "@/shared/Outline"
import { Player } from "@/shared/Player"
import { useTrail } from "@/shared/trail"

export const PREVIEW_LINE = "A Course draft, played as a learner would. Nothing of it is kept."

const previewPath = (id: string) => `/forge/preview/${encodeURIComponent(id)}`
const activityPath = (id: string, key: string, review = false) => `${previewPath(id)}/${encodeURIComponent(key)}${review ? "?mode=Review" : ""}`

/** Takes a Preview of a Course project's newest revision, and opens it. */
export function usePreviewStart() {
  const navigate = useNavigate()
  return useMutation({
    mutationFn: (project: number) => api<Preview>(`/api/forge/projects/${project}/preview`, {}),
    onSuccess: (p) => navigate(previewPath(p.id)),
  })
}

/** An answer that means the Preview is over: it ended, timed out, is not this login's (404), or went stale (409). */
const over = (e: unknown) => e instanceof ApiError && (e.status === 404 || e.status === 409)

/** The Preview at this address, or once it is over what stands in for it: why, and the way back to its project. */
function usePreview(id: string) {
  // Never served from an earlier visit: a Preview that ended since must not show what it was.
  const pv = useQuery({ queryKey: ["preview", id], queryFn: () => api<Preview>(`/api/previews/${encodeURIComponent(id)}`), retry: false, gcTime: 0 })
  const [gone, setGone] = useState("")
  // Kept from the last good read, so an ended Preview still leads back to its project.
  const projectID = useRef(0)
  if (pv.data) projectID.current = pv.data.projectId
  const project = projectID.current ? `/forge/projects/${projectID.current}` : "/forge/projects"
  // Any refusal, or a refetch that failed, replaces the whole view: what the Preview was is never shown beside it.
  const failed = gone || (pv.isError ? pv.error.message : "")
  const instead = (failed || !pv.data) && (
    <>
      <PageHeader title="Preview" line={PREVIEW_LINE} />
      {failed ? (
        <div className="grid max-w-xl gap-3">
          <Note tone="bad" role="alert">{failed}</Note>
          <Button asChild className="w-fit"><Link to={project}><RotateCcw aria-hidden /> Back to {projectID.current ? "the project" : "the Forge"} to take a fresh one</Link></Button>
        </div>
      ) : <p role="status" className="text-small text-muted">Opening the Preview...</p>}
    </>
  )
  return { p: failed ? undefined : pv.data, instead, project, setGone }
}

/** One Preview: the activities of the revision it plays, and End. */
export function PreviewPage() {
  const { id = "" } = useParams()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { p, instead, project, setGone } = usePreview(id)
  useTrail(p && { name: p.title, to: project }, p && `Preview: ${p.title}`)
  const end = useMutation({
    mutationFn: () => api(`/api/previews/${encodeURIComponent(id)}/end`, {}),
    onSuccess: () => {
      qc.removeQueries({ queryKey: ["preview", id] })
      navigate(project)
    },
    onError: (e) => over(e) && setGone(e.message),
  })
  if (!p) return instead
  return (
    <>
      <PageHeader title={`Preview: ${p.title}`} line={PREVIEW_LINE} />
      <ul className="-mt-2 mb-4.5 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-small text-muted" aria-label="At a glance">
        <li><Badge tone="warn"><FlaskConical aria-hidden />Preview</Badge></li>
        <li>revision {p.revision}</li>
        <li>{p.activities.length} {p.activities.length === 1 ? "activity" : "activities"}</li>
        <li>ends by {minute(p.expiresAt)} unless used</li>
      </ul>
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(320px,0.42fr)]">
        <div className="grid min-w-0 gap-5">
          <section aria-labelledby="acts-title">
            <h2 id="acts-title" className="section-title mb-3">Outline</h2>
            <ol className="grid gap-3" aria-label="Outline">
              {p.activities.map((a, i) => (
                <OutlineRow key={a.key} n={i + 1} of={p.activities.length} title={a.title}
                  what={<>{KIND_WORD[a.kind] ?? "Activity"} · {MOVE_ON[a.moveOn] ?? a.moveOn}</>}
                  actions={<>
                    <Button asChild size="sm" variant="plain"><Link to={activityPath(p.id, a.key, true)}><Eye aria-hidden /> Review<span className="sr-only"> {a.title}</span></Link></Button>
                    <Button asChild size="sm" variant="normal"><Link to={activityPath(p.id, a.key)}><Play aria-hidden /> Play<span className="sr-only"> {a.title}</span></Link></Button>
                  </>} />
              ))}
            </ol>
          </section>
        </div>
        <aside className="panel grid gap-3 lg:sticky lg:top-19" aria-labelledby="snap-title">
          <h2 id="snap-title" className="section-title">This Preview</h2>
          <p className="text-small text-muted">
            It plays revision {p.revision} of the project. A newer revision, or a new release of a Range design it launches, ends it.
          </p>
          {end.isError && <Note tone="bad" role="alert">{end.error.message}</Note>}
          <Button variant="normal" className="w-fit" disabled={end.isPending} onClick={() => end.mutate()}><Power aria-hidden /> End Preview</Button>
        </aside>
      </div>
    </>
  )
}

/** One activity of a staff Preview, played as a learner's is. */
export function PreviewActivity() {
  const { id = "", unit = "" } = useParams()
  const [params] = useSearchParams()
  const { p, instead, project } = usePreview(id)
  const a = p?.activities.find((x) => x.key === unit)
  useTrail(p && { name: p.title, to: project }, p && { name: "Preview", to: previewPath(id) }, a?.title)
  if (!p) return instead
  if (!a) return <Navigate to={previewPath(id)} replace />
  const review = params.get("mode") === "Review"
  const at = `/api/previews/${encodeURIComponent(id)}`
  return <Player key={`${unit}/${review}`} review={review} target={{
    key: `preview/${id}`, course: p.title, edition: `draft, revision ${p.revision}`,
    around: { back: previewPath(id), label: `Preview: ${p.title}`, here: unit, units: p.activities.map((x) => ({ key: x.key, kind: x.kind, title: x.title, to: activityPath(id, x.key) })) },
    launch: async (r) => `${at}/launches/${(await api<{ id: number }>(`${at}/aus/${a.index}/launch`, { mode: r ? "Review" : "Normal" })).id}`,
    path: (r) => activityPath(id, unit, r),
    files: `${at}/files`,
    preview: true,
  }} />
}
