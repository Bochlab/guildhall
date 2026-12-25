import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Me, Class, ClassInstructor, ClassMember, Person, ClassRequest, ClassProgress } from "@/api/types"
import { Fragment, useState } from "react"
import { useNavigate, useParams, Link } from "react-router"
import { Avatar, Badge, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { Check, Pencil, Plus, UserPlus } from "lucide-react"
import { InviteForm } from "@/shared/InviteForm"
import { plural } from "@/lib/course"
import { levelOf } from "@/lib/level"
import { ConfirmWindow } from "@/components/Window"
import { Cell, FilterLine, found, Listing, NoCell, paged, ShowMore, Table } from "@/shared/Listing"
import { usePage } from "@/shared/page"
import { useLive } from "@/shared/live"
import { PeopleTable, StateOf, Who } from "@/shared/PeopleTable"
import { useTrail } from "@/shared/trail"
import { evidenceOf, campaignNext } from "@/lib/home"
import { UnitsBar, StandingBadges } from "./Progress"
import { useMoveTo } from "@/shared/ClassOf"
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
  const shown = all.filter((c) => found(search, [c.name, ...c.members.map((m) => m.email), ...c.instructors.map((m) => m.email)]))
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
      <ShowMore shown={Math.min(max, shown.length)} total={shown.length} step={CLASSES} onMore={() => setMax(max + CLASSES)} />
    </>
  )
}

/** Everyone on this install, to read: an Admin changes people on the Admin site. */
export function Everyone() {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const l = usePage<Person>("people", "/api/people/page")
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [taking, setTaking] = useState<Person>()
  const [gone, setGone] = useState("")
  const name = new Map((classes.data ?? []).map((c) => [c.id, c.name]))
  return (
    <>
      <PageHeader title="Everyone" line="Everyone on this install, with their role and Class. An Admin changes roles." />
      <div role="status">{gone && <Note tone="ok" className="mb-4">The invite of {gone} is taken back. Their link no longer works.</Note>}</div>
      <Listing what="people" {...paged(l)} empty={null}>
        <PeopleTable people={l.data?.items ?? []} me={me?.email} className={(p) => name.get(p.classId)} to={me?.isAdmin ? (p) => `/admin/people?person=${p.id}` : undefined}
        status={me?.isAdmin ? undefined : (p) => <span className="flex flex-wrap items-center gap-1.5"><StateOf p={p} />{p.yourInvite && <Button variant="plain" size="sm" onClick={() => { setGone(""); setTaking(p) }}>Take back<span className="sr-only"> the invite of {p.email}</span></Button>}</span>} />
      </Listing>
      {taking && <TakeBack p={taking} onDone={() => { setGone(taking.email); setTaking(undefined) }} onCancel={() => setTaking(undefined)} />}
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
    <Table label="Classes" head={["Class", "Instructors", "Members", "Assigned"]}>
      {classes.map((c) => {
        const n = c.members.length
        return (
          <tr key={c.id}>
            <td><Link to={`/teach/classes/${c.id}`} className="opens text-body font-bold hover:text-accent">{c.name}<span className="sr-only">: open its progress</span></Link></td>
            <Cell label="Instructors">{c.instructors.length ? taughtBy(c.instructors) : <Badge tone="warn">No Instructor</Badge>}</Cell>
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
            {c.assigned.length ? <Cell label="Assigned">{c.assigned.map((a) => a.title).join(", ")}</Cell> : <NoCell />}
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
  const read = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const assigned = read.data?.find((c) => c.id === id)?.assigned
  // Assignments that name this Class and nobody else reach nobody once it is gone.
  const emptied = assigned?.filter((a) => a.alone).length ?? 0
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
      <PageHeader title={g?.name ?? "Class"} line={g ? `${g.instructors.length ? `Taught by ${taughtBy(g.instructors)}. ` : ""}${n} ${n === 1 ? "member" : "members"}, and where each stands on every Course they are taking.` : "Members and their progress in Courses and Campaigns."}>
        {g?.yours && !inviting && <Button onClick={() => setInviting(true)}><UserPlus aria-hidden /> Invite people</Button>}
        {g && me?.isAdmin && !renaming && <Button variant="normal" onClick={() => setRenaming(true)}><Pencil aria-hidden /> Rename</Button>}
      </PageHeader>
      {g?.instructors.length === 0 && <Note tone="warn" className="mb-4">Nobody teaches this Class now. {me?.isAdmin ? "Add an Instructor below." : "Ask an Admin to add an Instructor."}</Note>}
      {g && renaming && <RenameForm id={id} name={g.name} onClose={() => setRenaming(false)} />}
      {inviting && <InviteForm classId={id} onClose={() => setInviting(false)} />}
      <FilterLine what="its people" total={n} shown={shown.length} value={search} onChange={setSearch} />
      {/* A failed read offers Retry and keeps the filter; it never says the Class is empty. Retry only reads. */}
      {q.isError && <ReadError what="This Class's progress" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} stale={!!g} className="mb-4" />}
      {q.isPending && <Loading what="the Class's progress" />}
      {q.isSuccess && n === 0 && (
        <EmptyState art="/art/empty-people.png" title="Nobody learns in this Class yet">{g?.yours ? "Invite people or add someone below, and their progress shows here." : "An Admin, or an Instructor of the Class, puts people in it."}</EmptyState>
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
      {g?.yours && <People id={id} name={g.name} instructors={g.instructors} />}
      {g && me?.isAdmin && <Button variant="plain" className="mt-4.5 text-danger hover:text-danger" onClick={() => setDeleting(true)}>Delete Class</Button>}
      {g && deleting && <DeleteClass id={id} name={g.name} n={n} onCancel={() => setDeleting(false)} />}
    </>
  )
}

/** The people of the Class, for whoever chooses them: each learns in it or teaches it. A person learns in one Class at a
 * time, and only comes from a Class of theirs. */
function People({ id, name, instructors }: { id: number; name: string; instructors: ClassMember[] }) {
  const people = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [adding, setAdding] = useState("")
  const [as, setAs] = useState<Role>("learner")
  const move = useMoveTo()
  const teach = useTeach(id)
  const all = (people.data ?? []).filter((p) => !p.deleting && !p.lms)
  const yours = new Set([0, ...(classes.data ?? []).filter((c) => c.yours).map((c) => c.id)])
  const teaches = (p: Person) => instructors.some((x) => x.id === p.id)
  const list = [...all.filter(teaches), ...all.filter((p) => p.classId === id && !teaches(p))]
  const className = (p: Person) => classes.data?.find((c) => c.id === p.classId)?.name
  const others = all.filter((p) => p.classId !== id && !teaches(p) && (yours.has(p.classId) || mayTeach(p)))
  const chosen = others.find((p) => p.id === Number(adding))
  const put = (p: number, role: Role | "out", done?: () => void) => {
    move.reset(); teach.reset()
    if (role === "instructor") teach.mutate({ personId: p, teaches: true }, { onSuccess: done })
    else if (role === "learner") move.mutate({ person: p, classId: id }, { onSuccess: done })
    else if (instructors.some((x) => x.id === p)) teach.mutate({ personId: p, teaches: false })
    else move.mutate({ person: p, classId: 0 })
  }
  const busy = move.isPending || teach.isPending
  const error = move.error ?? teach.error
  return (
    <section className="panel mt-4.5 max-w-3xl" aria-labelledby="members-title">
      <h2 id="members-title" className="section-title mb-1.5">People</h2>
      <p className="mb-3 text-small text-muted">What is assigned to {name} reaches whoever learns in it, from the day they join. A person learns in one Class at a time. Its Instructors choose who is in it, and may teach other Classes too.</p>
      {(people.isError || classes.isError) && <ReadError what="The people" error={(people.error ?? classes.error)!} onRetry={() => { people.refetch(); classes.refetch() }} retrying={people.isFetching || classes.isFetching} className="mb-3" />}
      <ul className="grid gap-1.5" aria-label={`People in ${name}`}>
        {list.map((p) => (
          <li key={p.id} className="flex flex-wrap items-center gap-2.5 border-b border-line pb-1.5 text-small">
            <span className="min-w-[min(100%,12rem)] flex-1"><b className="block">{nameOf(p.email)}</b><span className="text-small [overflow-wrap:anywhere] text-muted">{p.email}</span></span>
            {mayTeach(p) || teaches(p) ? (
              <select aria-label={`Role of ${p.email}`} value={teaches(p) ? "instructor" : "learner"} disabled={busy} onChange={(e) => put(p.id, e.target.value as Role)} className="input w-36">
                <option value="learner">Learner</option>
                <option value="instructor">Instructor</option>
              </select>
            ) : <span className="w-36 px-3 text-muted">Learner</span>}
            <Button type="button" variant="plain" size="sm" disabled={busy} onClick={() => put(p.id, "out")}>Remove<span className="sr-only"> {p.email}</span></Button>
          </li>
        ))}
      </ul>
      <form className="mt-3 flex flex-wrap items-end gap-2" onSubmit={(e) => { e.preventDefault(); if (chosen) put(chosen.id, mayTeach(chosen) ? as : "learner", () => setAdding("")) }}>
        <div className="min-w-[min(100%,14rem)] flex-1">
          <Label htmlFor="add-member" className="mb-1.5 text-small font-semibold">Add someone</Label>
          <select id="add-member" value={adding} onChange={(e) => setAdding(e.target.value)} className="input">
            <option value="">Choose a person</option>
            {others.map((p) => <option key={p.id} value={p.id}>{p.email}{className(p) ? ` (now in ${className(p)})` : ""}</option>)}
          </select>
        </div>
        {chosen && mayTeach(chosen) && (
          <div className="w-36">
            <Label htmlFor="add-as" className="mb-1.5 text-small font-semibold">Role</Label>
            <select id="add-as" value={as} onChange={(e) => setAs(e.target.value as Role)} className="input">
              <option value="learner">Learner</option>
              <option value="instructor">Instructor</option>
            </select>
          </div>
        )}
        <Button type="submit" variant="normal" disabled={!chosen || busy}><UserPlus aria-hidden /> Add</Button>
      </form>
      {error && <Note tone="bad" role="alert" className="mt-2">{error.message}</Note>}
    </section>
  )
}

type Role = "learner" | "instructor"

/** Whether the person may teach a Class: only staff do. */
const mayTeach = (p: Person) => !p.disabled && (p.isInstructor || p.isAdmin)

/** Has a person teach the Class, or teach it no more. */
function useTeach(id: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (req: ClassInstructor) => api(`/api/classes/${id}/instructors`, req),
    onSuccess: () => ["people", "classes", "class-progress", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
}

/** Who teaches a Class, in a line. */
const taughtBy = (xs: ClassMember[]) => xs.map((x) => nameOf(x.email)).join(", ")
