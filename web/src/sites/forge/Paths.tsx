import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { ArrowDown, ArrowUp, Plus, X } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { HomeCourse, PathDraft, StudyPath } from "@/api/types"
import { Button, EmptyState, Input, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { studyPaths } from "@/lib/paths"
import { mayEnter } from "@/lib/sites"
import { useMe } from "@/shared/me"
import { SearchBox } from "@/shared/SearchBox"

const base = "/api/forge/paths"
export function usePaths() {
  return useQuery({ queryKey: ["forge-paths"], queryFn: () => api<PathDraft[]>(base) })
}
const make = (title = "", courses: string[] = []): PathDraft => ({ id: 0, revision: 0, draft: { title, courses } })
const same = (a: StudyPath, b?: StudyPath) => !!b && a.title === b.title && a.courses.join("\n") === b.courses.join("\n")

export function Paths() {
  const me = useMe()
  const cache = useQueryClient()
  const paths = usePaths()
  const catalog = useQuery({ queryKey: ["path-courses"], queryFn: () => api<HomeCourse[]>(base + "/courses") })
  const [edit, setEdit] = useState<PathDraft>()
  const [switchTo, setSwitchTo] = useState<PathDraft>()
  const [dirty, setDirty] = useState(false)
  const [review, setReview] = useState<"publish" | "hide">()
  const [search, setSearch] = useState("")
  const [preview, setPreview] = useState(false)
  const [message, setMessage] = useState("")
  const save = useMutation({
    mutationFn: (op: "save" | "publish" | "hide") => api<{ id: number }>(base + (op === "save" ? "" : "/" + op), edit),
    onSuccess: async ({ id }, op) => {
      setDirty(false)
      setReview(undefined)
      const result = await paths.refetch()
      setEdit(result.data?.find(p => p.id === id))
      void cache.invalidateQueries({ queryKey: ["home"] })
      setMessage(op === "save" ? "Draft saved. Review the order before publishing." : op === "publish" ? "Published in Learn." : "Hidden from Learn. Assigned Campaigns are unchanged.")
    },
  })
  const open = (p: PathDraft, confirmed = false) => {
    if (dirty && !confirmed) { setSwitchTo(p); return }
    setSwitchTo(undefined); setDirty(false); setMessage(""); setSearch(""); setPreview(false); save.reset(); setEdit(p) }
  const update = (changes: Partial<StudyPath>) => {
    if (edit) { setDirty(true); setMessage(""); setEdit({ ...edit, draft: { ...edit.draft, ...changes } }) }
  }
  const catalogBySlug = new Map(catalog.data?.map(c => [c.slug, c]))
  const legacy = studyPaths(catalog.data).filter(p => !paths.data?.some(d => d.draft.title === p.title || d.published?.title === p.title))
  const all = [...paths.data ?? [], ...legacy.map(p => make(p.title, p.courses.map(c => c.slug)))]
  const draft = edit?.draft
  const slugs = draft?.courses ?? []
  const unavailable = slugs.some(s => catalogBySlug.get(s)?.status !== "public")
  const saved = edit?.id && draft && same(draft, paths.data?.find(p => p.id === edit.id)?.draft)
  function move(index: number, step: number) {
    const next = [...slugs]
    next.splice(index + step, 0, ...next.splice(index, 1))
    update({ courses: next })
    requestAnimationFrame(() => document.getElementById("step-" + (index + step))?.focus())
  }
  const title = (slug: string) => catalogBySlug.get(slug)?.title ?? slug
  return <>
    {switchTo && <ConfirmWindow title="Discard unsaved Path changes?" action="Discard changes" tone="danger" busy={false} onCancel={() => setSwitchTo(undefined)} onConfirm={() => open(switchTo, true)}>
      <p>Stay here to save this draft, or discard your changes to open another Path.</p>
    </ConfirmWindow>}
    <PageHeader title="Paths" line="Arrange public Courses in the order learners should take them. A Campaign keeps its own copy.">
      <Button variant={edit ? "add" : "primary"} disabled={save.isPending} onClick={() => open(make())}><Plus aria-hidden />New Path</Button>
    </PageHeader>
    {[paths, catalog].map((q, n) => q.isError && <ReadError key={n} what={n ? "Courses" : "Paths"} error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} />)}
    {(paths.isPending || catalog.isPending) && <Loading what="Paths and Courses" />}
    {paths.isSuccess && catalog.isSuccess && <div className="grid items-start gap-5 lg:grid-cols-[minmax(14rem,1fr)_minmax(0,2.5fr)]">
      <section className="grid gap-2"><h2 className="section-title">Your Paths</h2>
        {!all.length && <p className="text-muted">Create a Path with two or more Courses.</p>}
        {all.map(p => <button key={p.id || p.draft.title} className="panel text-left hover:border-accent aria-pressed:border-accent" aria-pressed={edit?.draft.title === p.draft.title} disabled={save.isPending} onClick={() => open(p)}>
          <b className="block [overflow-wrap:anywhere]">{p.draft.title}</b>
          <span className="text-small text-muted">{p.draft.courses.length} Courses · {!p.id ? "From Course tags" : same(p.draft, p.published) ? "Published" : p.published ? "Unpublished changes" : "Draft"}</span>
        </button>)}
      </section>
      {!draft || !edit ? <EmptyState title={all.length ? "Choose a Path to review" : "Start with a learning goal"}>Select Courses, arrange them, then preview the sequence before publishing.</EmptyState> :
        <section className="panel grid min-w-0 gap-4">
          <div className="flex flex-wrap items-center justify-between gap-2"><h2 className="section-title">{preview ? "Learner preview" : "Course order"}</h2>
            <Button variant={preview ? "edit" : "normal"} onClick={() => setPreview(!preview)}>{preview ? "Edit Path" : "Preview"}</Button>
          </div>
          <fieldset disabled={save.isPending} className="grid min-w-0 gap-3">
            {preview ? <h3 className="name">{draft.title || "Untitled Path"}</h3> : <label>Path name<Input value={draft.title} maxLength={160} onChange={e => update({ title: e.target.value })} /></label>}
            {unavailable && <Note tone="warn">Every Course must be public and published before this Path can appear in Learn.</Note>}
            {!slugs.length && <p className="text-muted">Add a first Course below.</p>}
            <ol className="divide-y divide-border">{slugs.map((slug, i) => {
              const c = catalogBySlug.get(slug)
              return <li key={slug} className="flex flex-wrap items-center gap-2 py-2">
                <span>{i + 1}.</span><img className="h-12 w-20 rounded-md object-cover" alt="" src={c?.banner ? `/api/courses/${c.id}/files/banner.png` : "/art/banner-generic.png"} />
                <b id={"step-" + i} tabIndex={-1} className="min-w-32 flex-1 [overflow-wrap:anywhere]">{title(slug)}{!c ? " · Unavailable" : c.status !== "public" && " · Private"}</b>
                {!preview && <span className="flex gap-1">
                  <Button variant="normal" size="icon" aria-label={"Move up " + title(slug)} disabled={!i} onClick={() => move(i, -1)}><ArrowUp /></Button>
                  <Button variant="normal" size="icon" aria-label={"Move down " + title(slug)} disabled={i === slugs.length - 1} onClick={() => move(i, 1)}><ArrowDown /></Button>
                  <Button variant="plain" size="icon" aria-label={"Remove " + title(slug)} onClick={() => update({ courses: slugs.filter(s => s !== slug) })}><X /></Button>
                </span>}
              </li>
            })}</ol>
            {!preview && <>
              <SearchBox label="Find published Courses" value={search} onChange={setSearch} />
              <div className="grid max-h-64 gap-1 overflow-auto">
                {catalog.data.filter(c => !slugs.includes(c.slug) && c.title.toLowerCase().includes(search.trim().toLowerCase())).map(c =>
                  <Button key={c.id} className="h-auto justify-start whitespace-normal text-left" variant="add" onClick={() => update({ courses: [...slugs, c.slug] })}><Plus aria-hidden />Add {c.title}{c.status === "private" && " · Private"}</Button>)}
                {!catalog.data.length && <Link to="/forge/projects" className="underline">Publish a Course first</Link>}
              </div>
            </>}
          </fieldset>
          <div role="status">{message}</div>
          {save.isError && !review && <Note tone="bad" role="alert">{save.error.message}</Note>}
          <div className="flex flex-wrap gap-2">
            {!saved ? <Button disabled={save.isPending || !draft.title.trim() || slugs.length < 2} onClick={() => save.mutate("save")}>Save draft</Button> :
              !same(draft, edit.published) && (me?.isAdmin ? <Button disabled={save.isPending || unavailable} onClick={() => setReview("publish")}>Review and publish</Button> : <p>An Admin can review and publish this draft.</p>)}
            {edit.published && mayEnter(me, "teach") && <Button asChild variant="normal"><Link to={"/teach/assignments/new?" + new URLSearchParams([["kind","campaign"], ["path",edit.published.title], ...edit.published.courses.map(s => ["step", s])])}>Assign published Path</Link></Button>}
            {edit.published && me?.isAdmin && <Button disabled={!saved || save.isPending} variant="plain" onClick={() => setReview("hide")}>Hide from Learn</Button>}
          </div>
          {review && <ConfirmWindow title={review === "publish" ? "Publish this Path?" : "Hide this Path?"} action={review === "publish" ? "Publish Path" : "Hide Path"} tone={review === "publish" ? "primary" : "danger"} busy={save.isPending} onCancel={() => setReview(undefined)} onConfirm={() => save.mutate(review)}>
            <p>{draft.title} · {slugs.map(title).join(" → ")}</p><p>Existing Campaigns and learner records stay unchanged.</p>
            {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
          </ConfirmWindow>}
        </section>}
    </div>}
  </>
}
