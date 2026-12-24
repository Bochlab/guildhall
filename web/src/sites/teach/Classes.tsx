import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Me, Class, Person, ClassRequest, Assignment, ClassProgress } from "@/api/types"
import { Fragment, useState } from "react"
import { useNavigate, useParams, Link } from "react-router"
import { Avatar, Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError, roleOf } from "@/components/ui"
import { Check, Pencil, Plus, UserPlus } from "lucide-react"
import { InviteForm } from "@/shared/InviteForm"
import { plural } from "@/lib/course"
import { levelOf } from "@/lib/level"
import { ConfirmWindow } from "@/components/Window"
import { Cell, FilterLine, found, NoCell, ShowMore, Table } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { PeopleTable, StateOf, Who } from "@/shared/PeopleTable"
import { useTrail } from "@/shared/trail"
import { evidenceOf, campaignNext } from "@/lib/home"
import { UnitsBar, StandingBadges } from "./Progress"
import { useMoveTo, ClassOf } from "@/shared/ClassOf"
import { useKept } from "@/shared/place"
import { RangeLinks } from "./RangeLinks"

const CLASSES = 25

/** Every Class: who is in it and what is assigned to it. Staff make them; an Admin renames and deletes them. */
export function Classes() {
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [form, setForm] = useState<"make" | "invite">() // one at a time, so the page keeps one primary action
  const [search, setSearch] = useKept("search", "")
  const [max, setMax] = useKept("max", CLASSES)
  const all = classes.data ?? []
  const shown = all.filter((c) => found(search, [c.name, ...c.members.map((m) => m.email)]))
  return (
    <>
      <PageHeader title="Classes" line="Each intake of people as one Class: who is in it, and what is assigned to it.">
        {!form && <Button variant="normal" onClick={() => setForm("invite")}><UserPlus aria-hidden /> Invite people</Button>}
        {!form && all.length > 0 && <Button onClick={() => setForm("make")}><Plus aria-hidden /> New Class</Button>}
      </PageHeader>
      {form === "invite" && <InviteForm onClose={() => setForm(undefined)} />}
      {form === "make" && <ClassForm onClose={() => setForm(undefined)} />}
      {classes.isError && <ReadError what="The Classes" error={classes.error} onRetry={() => classes.refetch()} retrying={classes.isFetching} stale={!!classes.data} className="mb-4" />}
      {classes.isPending && <Loading what="the Classes" />}
      <FilterLine what="Classes" total={all.length} shown={Math.min(max, shown.length)} value={search} onChange={(v) => { setSearch(v); setMax(CLASSES) }} />
      {classes.data && <ClassTable classes={shown.slice(0, max)} none={all.length === 0} onMake={form ? undefined : () => setForm("make")} />}
      <ShowMore shown={max} total={shown.length} step={CLASSES} onMore={() => setMax(max + CLASSES)} />
    </>
  )
}

/** Everyone on this install, to read: an Admin changes people on the Admin site. */
export function Everyone() {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const list = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [search, setSearch] = useKept("search", "")
  const [taking, setTaking] = useState<Person>()
  const [gone, setGone] = useState("")
  const name = new Map((classes.data ?? []).map((c) => [c.id, c.name]))
  const all = list.data ?? []
  const shown = all.filter((p) => found(search, [p.email, p.actor, roleOf(p), name.get(p.classId)]))
  return (
    <>
      <PageHeader title="Everyone" line="Everyone on this install, with their role and Class. An Admin changes roles." />
      <div role="status">{gone && <Note tone="ok" className="mb-4">The invite of {gone} is taken back. Their link no longer works.</Note>}</div>
      {list.isError && <ReadError what="The people" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what="the people" />}
      <FilterLine what="people" total={all.length} shown={shown.length} value={search} onChange={setSearch} />
      {shown.length > 0 && <PeopleTable people={shown} me={me?.email} className={(p) => name.get(p.classId)} to={me?.isAdmin ? (p) => `/admin/people?person=${p.id}` : undefined}
        status={me?.isAdmin ? undefined : (p) => <span className="flex flex-wrap items-center gap-1.5"><StateOf p={p} />{p.yourInvite && <Button variant="plain" size="sm" onClick={() => { setGone(""); setTaking(p) }}>Take back<span className="sr-only"> the invite of {p.email}</span></Button>}</span>} />}
      {taking && <TakeBack p={taking} onDone={() => { setGone(taking.email); setTaking(undefined) }} onCancel={() => setTaking(undefined)} />}
      {all.length > 0 && shown.length === 0 && <p className="text-small text-muted">Nobody matches this filter.</p>}
    </>
  )
}

/** Asks before an invite nobody has used goes, with the person it was for. */
function TakeBack({ p, onDone, onCancel }: { p: Person; onDone: () => void; onCancel: () => void }) {
  const qc = useQueryClient()
  const take = useMutation({
    mutationFn: () => api(`/api/invites/${p.id}/delete`, {}),
    onSuccess: () => { ["people", "classes", "class-progress", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })); onDone() },
  })
  return (
    <ConfirmWindow title={`Take back the invite of ${p.email}?`} action="Take back" busy={take.isPending} onConfirm={() => take.mutate()} onCancel={onCancel}>
      Their link stops working, and they leave their Class and Assignments. You can invite the email again.
      {take.isError && <p role="alert" className="mt-2 text-danger">{take.error.message}</p>}
    </ConfirmWindow>
  )
}

/** New Class: a name, and nothing else. People join it from their row. */
function ClassForm({ onClose }: { onClose: () => void }) {
  const qc = useQueryClient()
  const make = useMutation({
    mutationFn: (req: ClassRequest) => api("/api/classes", req),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["classes"] }); onClose() },
  })
  return (
    <section className="panel mb-4.5 max-w-xl" aria-labelledby="class-title">
      <h2 id="class-title" className="section-title mb-1">New Class</h2>
      <p className="mb-3 text-small text-muted">Then open it to put people in it. What is assigned to the Class reaches whoever is in it.</p>
      <form className="flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); make.mutate({ name: String(new FormData(e.currentTarget).get("name")) }) }}>
        <div className="min-w-[min(100%,14rem)] flex-1">
          <Label htmlFor="class-name" className="mb-1.5 text-small font-semibold">Name</Label>
          <Input id="class-name" name="name" required maxLength={80} autoComplete="off" autoFocus placeholder="SOC 2027-Q1" />
        </div>
        <Button type="submit" disabled={make.isPending}>Create</Button>
        <Button type="button" variant="plain" onClick={onClose}>Close</Button>
      </form>
      {make.isError && <Note tone="bad" role="alert" className="mt-2">{make.error.message}</Note>}
    </section>
  )
}

/** Every Class, with its members and what is assigned to it. */
function ClassTable({ classes, none, onMake }: { classes: Class[]; none: boolean; onMake?: () => void }) {
  const assignments = useQuery({ queryKey: ["assignments"], queryFn: () => api<Assignment[]>("/api/assignments") })
  if (none) {
    return (
      <EmptyState art="/art/empty-people.png" title="No Classes yet"
        action={onMake && <Button onClick={onMake}><Plus aria-hidden /> New Class</Button>}>
        Make one for each intake of people, such as SOC 2026-Q4. An Assignment to a Class reaches everyone in it, and whoever joins later.
      </EmptyState>
    )
  }
  if (classes.length === 0) return <EmptyState small title="No Classes match this search" />
  return (
    <Table label="Classes" head={["Class", "Members", "Assigned"]}>
      {classes.map((c) => {
        const assigned = (assignments.data ?? []).filter((a) => a.classes.some((x) => x.id === c.id))
        const n = c.members.length
        return (
          <tr key={c.id}>
            <td><Link to={`/teach/classes/${c.id}`} className="opens text-body font-bold hover:text-accent">{c.name}<span className="sr-only">: open its progress</span></Link></td>
            <Cell label="Members">
              {n === 0 ? <span className="text-muted">Nobody yet</span> : (
                <span className="flex flex-wrap items-center gap-2">
                  <span className="flex -space-x-1.5" aria-hidden>
                    {c.members.slice(0, AVATARS_SHOWN).map((m) => <Avatar key={m.id} email={m.email} avatar={m.avatar} size={24} />)}
                  </span>
                  <span>{n} {n === 1 ? "member" : "members"}</span>
                </span>
              )}
            </Cell>
            {assigned.length ? <Cell label="Assigned">{assigned.map((a) => a.title).join(", ")}</Cell> : <NoCell />}
          </tr>
        )
      })}
    </Table>
  )
}

const AVATARS_SHOWN = 6

/** A new name for a Class. */
function RenameForm({ id, name, onClose }: { id: number; name: string; onClose: () => void }) {
  const qc = useQueryClient()
  const rename = useMutation({
    mutationFn: (req: ClassRequest) => api(`/api/classes/${id}`, req),
    onSuccess: () => { ["classes", "class-progress", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })); onClose() },
  })
  return (
    <form className="mb-4.5 flex flex-wrap items-center gap-2" onSubmit={(e) => { e.preventDefault(); rename.mutate({ name: String(new FormData(e.currentTarget).get("name")) }) }}>
      <Input name="name" required maxLength={80} autoFocus defaultValue={name} aria-label={`New name for ${name}`} className="w-64 max-w-full" />
      <Button type="submit" variant="normal" disabled={rename.isPending}>Save</Button>
      <Button type="button" variant="plain" onClick={onClose}>Cancel</Button>
      {rename.isError && <Note tone="bad" role="alert" className="basis-full">{rename.error.message}</Note>}
    </form>
  )
}

/** Asks before a Class goes, once it is read what is assigned to it. */
function DeleteClass({ id, name, n, onCancel }: { id: number; name: string; n: number; onCancel: () => void }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const read = useQuery({ queryKey: ["assignments"], queryFn: () => api<Assignment[]>("/api/assignments") })
  const assigned = read.data?.filter((a) => a.classes.some((x) => x.id === id))
  // Assignments that name this Class and nobody else reach nobody once it is gone.
  const emptied = assigned?.filter((a) => a.classes.length === 1 && !a.people.some((p) => p.direct)).length ?? 0
  const del = useMutation({
    mutationFn: () => api(`/api/classes/${id}/delete`, {}),
    onSuccess: () => { navigate("/teach/classes"); ["classes", "people", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })) },
  })
  return (
    <ConfirmWindow title={`Delete the Class ${name}?`} action="Delete" disabled={!assigned} busy={del.isPending} onConfirm={() => del.mutate()} onCancel={onCancel}
      extra={read.isError && !assigned && <ReadError what="What is assigned to it" error={read.error} onRetry={() => read.refetch()} retrying={read.isFetching} className="mt-3" />}>
      {n === 0 ? "Nobody is in it." : `Its ${n === 1 ? "member is" : `${n} members are`} left in no Class.`}{" "}
      {!assigned ? !read.isError && "Reading what is assigned to it..." : assigned.length ? "What was assigned to it no longer reaches them; their Attempts, passes, and Ranges stay." : "Nothing is assigned to it."}
      {emptied > 0 && ` ${emptied === 1 ? "1 Assignment names" : `${emptied} Assignments name`} only this Class and will reach nobody.`}
      {assigned?.some((a) => a.kind === "campaign") && " To use another Class, remove the Campaign and make a new one."}
      {del.isError && <p role="alert" className="mt-2 text-danger">{del.error.message}</p>}
    </ConfirmWindow>
  )
}

/** One class: a Class's members against every Course they are taking. */
export function ClassPage() {
  const id = Number(useParams().id)
  const q = useLive<ClassProgress>(["class-progress", id], `/api/classes/${id}/progress`)
  const [search, setSearch] = useKept("search", "")
  const g = q.data
  useTrail(g?.name)
  const shown = (g?.members ?? []).filter((m) => found(search, [m.email]))
  const n = g?.members.length ?? 0
  const ranged = !!g?.members.some((m) => m.ranges.length)
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const [inviting, setInviting] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const [deleting, setDeleting] = useState(false)
  return (
    <>
      <PageHeader title={g?.name ?? "Class"} line={q.isSuccess ? `${n} ${n === 1 ? "member" : "members"}, and where each stands on every Course they are taking.` : "Members and their progress in Courses and Campaigns."}>
        {g?.yours && !inviting && <Button onClick={() => setInviting(true)}><UserPlus aria-hidden /> Invite people</Button>}
        {g && me?.isAdmin && !renaming && <Button variant="normal" onClick={() => setRenaming(true)}><Pencil aria-hidden /> Rename</Button>}
      </PageHeader>
      {g && renaming && <RenameForm id={id} name={g.name} onClose={() => setRenaming(false)} />}
      {inviting && <InviteForm classId={id} onClose={() => setInviting(false)} />}
      <FilterLine what="its people" total={n} shown={shown.length} value={search} onChange={setSearch} />
      {/* A failed read offers Retry and keeps the filter; it never says the Class is empty. Retry only reads. */}
      {q.isError && <ReadError what="This Class's progress" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} stale={!!g} className="mb-4" />}
      {q.isPending && <Loading what="the Class's progress" />}
      {q.isSuccess && n === 0 && (
        <EmptyState art="/art/empty-people.png" title="Nobody in this Class yet">{g?.yours ? "Invite people or add someone below, and their progress shows here." : "An Admin, or whoever made the Class, puts people in it."}</EmptyState>
      )}
      {g && n > 0 && (
        <>
          {shown.length === 0 ? <p className="text-small text-muted">Nobody matches this filter.</p> : (
            <Table label={`Progress of ${g.name}`} head={["Person", "Level", ...(ranged ? ["Range"] : []),
              ...g.campaigns.map((c) => (
                <Fragment key={`campaign-${c.id}`}>
                  <Link className="text-ink hover:underline" to={`/teach/assignments/${c.id}`}>{c.title}<span className="sr-only">: open the Campaign</span></Link>
                  <span className="block text-count font-normal">Campaign, {c.steps.length} Courses</span>
                </Fragment>
              )),
              ...g.courses.map((c) => (
                <Fragment key={c.slug}>
                  <Link className="text-ink hover:underline" to={evidenceOf(c.slug)}>{c.title}<span className="sr-only">: open its people</span></Link>
                  {c.assigned && <span className="ml-1.5 text-count font-normal">assigned</span>}
                </Fragment>
              ))]}>
              {shown.map((m) => (
                <tr key={m.id}>
                  <td className="sm:min-w-52"><Who email={m.email} avatar={m.avatar} /></td>
                  <Cell label="Level" className="whitespace-nowrap">{levelOf(m.xp)} <span className="text-muted">· {m.xp} XP</span></Cell>
                  {ranged && (m.ranges.length ? <Cell label="Range" className="sm:min-w-44"><RangeLinks ranges={m.ranges} of={m.email} at={`/teach/classes/${id}`} /></Cell> : <NoCell />)}
                  {g.campaigns.map((c) => {
                    const p = m.campaigns.find((x) => x.id === c.id)
                    if (!p) return <NoCell key={`campaign-${c.id}`} />
                    // As this member's Home shows it, and as the Campaign's roster does.
                    const next = campaignNext(p, c)
                    return (
                      <Cell key={`campaign-${c.id}`} label={c.title} className="sm:min-w-56">
                        <div className="grid gap-1">
                          <span className="flex flex-wrap items-center gap-1.5">
                            <span className="whitespace-nowrap">{p.stepsDone}/{p.steps.length} done</span>
                            <Badge tone={next.tone}>{next.label === "Finished" && <Check aria-hidden />}{next.label}</Badge>
                            {p.pastDue && <Badge tone="bad">Past due</Badge>}
                          </span>
                          {next.at?.slug ? (
                            <Link className="text-ink hover:underline [overflow-wrap:anywhere]" to={evidenceOf(next.at.slug, m.id, next.at.version)}>{next.text}<span className="sr-only">: open {m.email}'s evidence in {next.at.title}</span></Link>
                          ) : <span className="text-muted [overflow-wrap:anywhere]">{next.text}</span>}
                        </div>
                      </Cell>
                    )
                  })}
                  {g.courses.map((c) => {
                    const st = m.courses[c.slug]
                    if (!st) return <NoCell key={c.slug}><span className="sr-only">: not taking it</span></NoCell>
                    return (
                      <Cell key={c.slug} label={c.title} className="sm:min-w-44">
                        <Link className="grid gap-1 text-ink hover:underline" to={evidenceOf(c.slug, m.id)}>
                          {st.submitsAllowed ? <>
                            <span className="whitespace-nowrap">{st.submits ?? 0} of {plural(st.submitsAllowed, "Submit")}</span>
                            <span><Badge tone="warn">Waiting for review</Badge></span>
                          </> : <>
                            <UnitsBar s={st} who={`${nameOf(m.email)} in ${c.title}`} />
                            <StandingBadges s={st} />
                          </>}
                          <span className="sr-only">: open {m.email}'s evidence in {c.title}</span>
                        </Link>
                      </Cell>
                    )
                  })}
                </tr>
              ))}
            </Table>
          )}
          {!g.campaigns.length && !g.courses.length && <p className="mt-3 text-small text-muted">Nobody here is taking a Course yet: assign one to the Class on the Assignments page.</p>}
        </>
      )}
      {g?.yours && <Members id={id} name={g.name} />}
      {g && me?.isAdmin && <Button variant="plain" className="mt-4.5 text-danger hover:text-danger" onClick={() => setDeleting(true)}>Delete Class</Button>}
      {g && deleting && <DeleteClass id={id} name={g.name} n={n} onCancel={() => setDeleting(false)} />}
    </>
  )
}

/** Who is in the class, for whoever chooses that: a person is in one class at a time, and only comes from a class of theirs. */
function Members({ id, name }: { id: number; name: string }) {
  const people = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [adding, setAdding] = useState("")
  const add = useMoveTo()
  const all = (people.data ?? []).filter((p) => !p.deleting && !p.lms)
  const yours = new Set([0, ...(classes.data ?? []).filter((c) => c.yours).map((c) => c.id)])
  const inIt = all.filter((p) => p.classId === id)
  const className = (p: Person) => classes.data?.find((c) => c.id === p.classId)?.name
  return (
    <section className="panel mt-4.5 max-w-3xl" aria-labelledby="members-title">
      <h2 id="members-title" className="section-title mb-1.5">Who is in it</h2>
      <p className="mb-3 text-small text-muted">A person is in one Class at a time. What is assigned to {name} reaches whoever is in it, from the day they join.</p>
      {(people.isError || classes.isError) && <ReadError what="The people" error={(people.error ?? classes.error)!} onRetry={() => { people.refetch(); classes.refetch() }} retrying={people.isFetching || classes.isFetching} className="mb-3" />}
      <ul className="grid gap-1.5" aria-label={`People in ${name}`}>
        {inIt.map((p) => (
          <li key={p.id} className="flex flex-wrap items-center gap-2.5 border-b border-line pb-1.5 text-small">
            <span className="min-w-[min(100%,12rem)] flex-1"><b className="block">{nameOf(p.email)}</b><span className="text-small [overflow-wrap:anywhere] text-muted">{p.email}</span></span>
            <div className="w-44"><ClassOf p={p} classes={classes.data ?? []} /></div>
          </li>
        ))}
      </ul>
      <form className="mt-3 flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); add.mutate({ person: Number(adding), classId: id }, { onSuccess: () => setAdding("") }) }}>
        <div className="min-w-[min(100%,14rem)] flex-1">
          <Label htmlFor="add-member" className="mb-1.5 text-small font-semibold">Add someone</Label>
          <select id="add-member" value={adding} onChange={(e) => setAdding(e.target.value)} className="input">
            <option value="">Choose a person</option>
            {all.filter((p) => p.classId !== id && yours.has(p.classId)).map((p) => <option key={p.id} value={p.id}>{p.email}{className(p) ? ` (now in ${className(p)})` : ""}</option>)}
          </select>
        </div>
        <Button type="submit" variant="normal" disabled={!adding || add.isPending}><UserPlus aria-hidden /> Add</Button>
      </form>
      {add.isError && <Note tone="bad" role="alert" className="mt-2">{add.error.message}</Note>}
    </section>
  )
}
