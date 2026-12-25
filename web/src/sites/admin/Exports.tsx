import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Download, FileOutput } from "lucide-react"
import { type FormEvent, useState } from "react"
import { api } from "@/api/client"
import type { Course, Person, RecordExport, RecordExportRequest } from "@/api/types"
import { Badge, Button, EmptyState, Input, Loading, nameOf, Note, PageHeader, ReadError, ReadState } from "@/components/ui"
import { minute } from "@/lib/format"
import { Cell, Table } from "@/shared/Listing"

const day = (d: FormDataEntryValue | null, after = 0) => { if (!d) return undefined; const [y, m, x] = String(d).split("-").map(Number); return new Date(y, m - 1, x + after).toISOString() }

/** The learning records as files: making one, and those made in the last day. */
export function Exports() {
  const qc = useQueryClient()
  const [kind, setKind] = useState("results")
  const people = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const courses = useQuery({ queryKey: ["courses"], queryFn: () => api<Course[]>("/api/courses") })
  const titles = new Map((courses.data ?? []).map((c) => [c.slug, c.title])) // one entry per Course, not per version
  const made = useQuery({ queryKey: ["exports"], queryFn: () => api<RecordExport[]>("/api/records/exports"), refetchInterval: 60_000 })
  const start = useMutation({
    mutationFn: (r: RecordExportRequest) => api<RecordExport>("/api/records/exports", r),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["exports"] }),
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    start.mutate({ kind, filters: { person: Number(f.get("person")) || undefined, course: String(f.get("course") ?? "") || undefined, since: day(f.get("from")), until: day(f.get("to"), 1) } })
  }
  const email = (id?: number) => (id ? people.data?.find((p) => p.id === id)?.email ?? `person ${id}` : "Everyone")
  return (
    <>
      <PageHeader title="Exports" line="The learning records as a file, for a report or another system." />
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(320px,0.5fr)_minmax(0,1fr)]">
        <form className="panel grid gap-3" aria-labelledby="export-title" onSubmit={submit}>
          <h2 id="export-title" className="section-title">New export</h2>
          <ReadState query={people} what="people" /><ReadState query={courses} what="Courses" />
          <div><label htmlFor="export-kind" className="slot-label">What</label>
            <select id="export-kind" value={kind} onChange={(e) => setKind(e.target.value)} className="input" aria-describedby="export-hint">
              <option value="results">Results</option>
              <option value="statements">Statements of one person</option>
            </select>
            <p id="export-hint" className="mt-1.5 text-small text-muted">{kind === "results"
              ? "Every Attempt, signed Exam, Course standing and completed Campaign. People are in it by number, without a name."
              : "Every xAPI statement of one person, as Guildhall stored it. Treat the file as personal data."}</p></div>
          <div><label htmlFor="export-person" className="slot-label">Person</label>
            <select id="export-person" name="person" required={kind === "statements"} className="input">
              <option value="">{kind === "statements" ? "Choose a person" : "Everyone"}</option>
              {people.data?.map((p) => <option key={p.id} value={p.id}>{p.email}</option>)}
            </select></div>
          {kind === "results" && <div><label htmlFor="export-course" className="slot-label">Course</label>
            <select id="export-course" name="course" className="input">
              <option value="">Every Course</option>
              {[...titles].map(([slug, title]) => <option key={slug} value={slug}>{title}</option>)}
            </select></div>}
          <div className="flex flex-wrap gap-3">
            <div className="min-w-36 flex-1"><label htmlFor="export-from" className="slot-label">From</label><Input id="export-from" name="from" type="date" /></div>
            <div className="min-w-36 flex-1"><label htmlFor="export-to" className="slot-label">To</label><Input id="export-to" name="to" type="date" /></div>
          </div>
          <Button type="submit" className="w-fit" disabled={start.isPending}><FileOutput aria-hidden /> {start.isPending ? "Making it..." : "Make the export"}</Button>
          <div role="status">
            {start.isPending && <p className="text-small text-muted">Guildhall reads every record it is about. Stay on this page until it is there.</p>}
            {start.isSuccess && <Note tone="ok">{start.data.total === 0 ? "No record matches, so the file is empty." : `Ready to download: ${items(start.data)}.`}</Note>}
          </div>
          {start.isError && <Note tone="bad" role="alert">{start.error.message}</Note>}
        </form>
        <section aria-labelledby="made-title">
          <h2 id="made-title" className="section-title mb-2">Ready to download</h2>
          {made.isError && <ReadError what="The exports" error={made.error} onRetry={() => made.refetch()} retrying={made.isFetching} stale={!!made.data} className="mb-4" />}
          {made.isPending && <Loading what="the exports" />}
          {made.data?.length === 0 && <EmptyState small title="No export is kept now">Guildhall deletes each one a day after it was made.</EmptyState>}
          {!!made.data?.length && (
            <Table label="Exports" head={["Export", "About", "Made", "Kept until", null]}>
              {made.data.map((x) => (
                <tr key={x.id}>
                  <td><b className="block">{x.kind === "results" ? "Results" : "Statements"}</b><span className="text-small text-muted">{items(x)}</span></td>
                  <Cell label="About"><span className="[overflow-wrap:anywhere]">{email(x.filters.person)}</span>{x.filters.course && <> <Badge tone="dim">{titles.get(x.filters.course) ?? x.filters.course}</Badge></>}<Dates x={x} /></Cell>
                  <Cell label="Made">{minute(x.created)}</Cell>
                  <Cell label="Kept until">{minute(x.expires)}</Cell>
                  <td><Button asChild size="sm" variant="normal"><a href={`/api/records/exports/${x.id}/file`} download><Download aria-hidden /> Download<span className="sr-only"> the {x.kind} of {nameOf(email(x.filters.person))} made {minute(x.created)}</span></a></Button></td>
                </tr>
              ))}
            </Table>
          )}
          <p className="mt-3 text-small text-muted">Each file has one record to a line, as JSON. Guildhall deletes an export after a day, and all of them when it erases a person. A file you downloaded is yours to delete.</p>
        </section>
      </div>
    </>
  )
}

const items = (x: RecordExport) => `${x.total.toLocaleString("en")} ${x.total === 1 ? "record" : "records"}`

function Dates({ x: { filters: { since, until } } }: { x: RecordExport }) {
  if (!since && !until) return null
  return <span className="block text-small text-muted">{since && `from ${minute(since)}`} {until && `until ${minute(until)}`}</span>
}
