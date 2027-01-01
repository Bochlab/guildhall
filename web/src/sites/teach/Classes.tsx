import { useQuery, useQueryClient, useMutation, type UseQueryResult } from "@tanstack/react-query"
import { ApiError, api } from "@/api/client"
import type { Class, ClassCount, Organization, ClassInstructor, ClassMember, Person, ClassRequest, ClassProgress, ClassMemberProgress, ClassCourse, ClassCampaign, CampaignProgress, CourseStanding } from "@/api/types"
import { Fragment, useEffect, useId, useRef, useState } from "react"
import { useNavigate, useParams, useSearchParams, Link } from "react-router"
import { Avatar, Badge, Bar, Button, EmptyState, Input, Label, Loading, nameOf, Note, PageHeader, ReadError, ReadState } from "@/components/ui"
import { Check, ChevronDown, Pencil, Plus, UserPlus } from "lucide-react"
import { InviteForm } from "@/shared/InviteForm"
import { plural } from "@/lib/course"
import { inDays, isoDay, minute } from "@/lib/format"
import { levelOf } from "@/lib/level"
import { ConfirmWindow, FormWindow, Window } from "@/components/Window"
import type { Pickable } from "@/lib/pick"
import { PeoplePicker, PersonFinder, usePickable, useSelection } from "@/shared/Picker"
import { Review } from "@/shared/Review"
import { Cell, FilterLine, found, Listing, NoCell, paged, ShowMore, Table } from "@/shared/Listing"
import { usePage } from "@/shared/page"
import { useLive } from "@/shared/live"
import { PeopleTable, stateOf, Who } from "@/shared/PeopleTable"
import { useTrail } from "@/shared/trail"
import { evidenceOf, campaignNext } from "@/lib/home"
import { useCounts } from "./Courses"
import { UnitsBar, StandingBadges, ClassMissedItems } from "./Progress"
import { CARDS } from "@/shared/Art"
import { useLearn } from "@/shared/ClassesOf"
import { useKept } from "@/shared/place"
import { RangeLinks } from "./RangeLinks"
import { useMe } from "@/shared/me"

const CLASSES = 25

function useClasses() {
  return useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
}

/** Every Class: who is in it and what is assigned to it. Staff make them; an Admin renames and deletes them. */
export function Classes() {
  const classes = useClasses()
  const [form, setForm] = useState<"make" | "invite">() // one at a time, so the page keeps one primary action
  const [search, setSearch] = useKept("search", "")
  const [max, setMax] = useKept("max", CLASSES)
  const all = classes.data ?? []
  const shown = all.filter((c) => found(search, [c.name, ...c.members.map((m) => m.email), ...c.instructors.map((m) => m.email)]))
  return (
    <>
      <PageHeader title="Classes">
        {!form && <Button variant="add" onClick={() => setForm("invite")}><UserPlus aria-hidden /> Invite people</Button>}
        {!form && all.length > 0 && <Button onClick={() => setForm("make")}><Plus aria-hidden /> New Class</Button>}
      </PageHeader>
      {form === "invite" && <InviteForm onClose={() => setForm(undefined)} />}
      {form === "make" && <ClassForm onClose={() => setForm(undefined)} />}
      {classes.isError && <ReadError what="The Classes" error={classes.error} onRetry={() => classes.refetch()} retrying={classes.isFetching} stale={!!classes.data} className="mb-4" />}
      {classes.isPending && <Loading what="the Classes" />}
      <FilterLine what="Classes" total={all.length} shown={Math.min(max, shown.length)} value={search} onChange={(v) => { setSearch(v); setMax(CLASSES) }} />
      {classes.data && <ClassCards classes={shown.slice(0, max)} none={all.length === 0} onMake={form ? undefined : () => setForm("make")} />}
      <ShowMore shown={Math.min(max, shown.length)} total={shown.length} step={CLASSES} onMore={() => setMax(max + CLASSES)} />
    </>
  )
}

/** Everyone on this install, to read: an Admin changes people on the Admin site. */
export function Everyone() {
  const me = useMe()
  const l = usePage<Person>("people", "/api/people/page")
  const classes = useClasses()
  const [taking, setTaking] = useState<Person>()
  const [gone, setGone] = useState("")
  const name = new Map((classes.data ?? []).map((c) => [c.id, c.name]))
  return (
    <>
      <PageHeader title="Everyone" />
      <div role="status">{gone && <Note tone="ok" className="mb-4">The invite of {gone} is taken back. Their link no longer works.</Note>}</div>
      <Listing what="people" {...paged(l)} empty={null}>
        <PeopleTable people={l.data?.items ?? []} me={me?.email} className={(p) => p.classIds.map((c) => name.get(c)).filter(Boolean).join(", ")} to={me?.isAdmin ? (p) => `/admin/people?person=${p.id}` : undefined}
        status={me?.isAdmin ? undefined : (p) => !p.yourInvite ? stateOf(p) : <span className="flex flex-wrap items-center gap-1.5">{stateOf(p)}<Button variant="plain" size="sm" onClick={() => { setGone(""); setTaking(p) }}>Take back<span className="sr-only"> the invite of {p.email}</span></Button></span>} />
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
      Their link stops working, and they leave their Classes and Assignments. You can invite the email again.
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

/** Every Class as a card: who teaches and learns in it, what it was given and how much of that is passed. */
function ClassCards({ classes, none, onMake }: { classes: Class[]; none: boolean; onMake?: () => void }) {
  const counts = useCounts()
  if (none) {
    return (
      <EmptyState art="/art/empty-people.png" title="No Classes yet"
        action={onMake && <Button onClick={onMake}><Plus aria-hidden /> New Class</Button>}>
        Make one for each intake of people, such as SOC 2026-Q4. An Assignment to a Class reaches everyone in it, and whoever joins later.
      </EmptyState>
    )
  }
  if (classes.length === 0) return <EmptyState small title="No Classes match this search" />
  return <ul className={CARDS} aria-label="Classes">{classes.map((c) => <ClassCard key={c.id} c={c} n={counts?.classes.find((x) => x.id === c.id)} />)}</ul>
}

function ClassCard({ c, n }: { c: Class; n?: ClassCount }) {
  const learners = c.members.length, [first, second, ...more] = c.assigned, today = isoDay(new Date())
  return (
    <li className="flex">
      <article className={`bp gap-3 p-4 [overflow-wrap:anywhere] ${n?.pastDue || !c.instructors.length ? "waits" : ""}`}>
        <div className="grid gap-0.5">
          <h2 className="name"><Link to={`/teach/classes/${c.id}`} className="opens">{c.name}<span className="sr-only">: open its progress</span></Link></h2>
          {c.instructors.length > 0 && <p className="text-small text-muted">Taught by {taughtBy(c.instructors)}</p>}
        </div>
        {(!c.instructors.length || !!n?.pastDue) && <p className="flex flex-wrap gap-1.5">
          {!c.instructors.length && <Badge tone="warn">No Instructor</Badge>}
          {!!n?.pastDue && <Badge tone="bad">{n.pastDue} past due</Badge>}
        </p>}
        <div className="flex min-h-7 flex-wrap items-center gap-2 text-small">
          {learners === 0 ? <span className="text-muted">Nobody yet</span> : <>
            <span className="flex -space-x-1.5" aria-hidden>{c.members.slice(0, AVATARS_SHOWN).map((m) => <Avatar key={m.id} email={m.email} avatar={m.avatar} size={28} />)}</span>
            <span>{plural(learners, "member")}</span>
          </>}
        </div>
        <p className="text-small">{first ? <><span className="text-muted">Given: </span>{[first, second].filter(Boolean).map((a) => a.title).join(", ")}{more.length > 0 && <span className="text-muted"> and {more.length} more</span>}</> : <span className="text-muted">Nothing is assigned to it</span>}</p>
        <div className="mt-auto grid gap-1.5 border-t border-line pt-3 text-small text-muted">
          {!!n?.all && <Bar label={`Passed in ${c.name}`} value={n.passed} max={n.all} />}
          <span className="flex flex-wrap justify-between gap-x-3">
            <span>{n?.all ? `${Math.round((100 * n.passed) / n.all)}% of its Courses passed` : "No progress to show yet"}</span>
            {n?.last && <span title={minute(n.last)}>{isoDay(n.last) === today ? "active today" : `last active ${inDays(isoDay(n.last), today)}`}</span>}
          </span>
        </div>
      </article>
    </li>
  )
}

const AVATARS_SHOWN = 6

/** What an Admin changes of a Class: its name, and the Organization whose Owners choose who learns in it too. */
function ChangeForm({ c, onClose }: { c: Pick<Class, "id" | "name" | "organizationId" | "organization">; onClose: () => void }) {
  const qc = useQueryClient()
  const orgs = useQuery({ queryKey: ["organizations"], queryFn: () => api<Organization[]>("/api/organizations") })
  const change = useMutation({
    mutationFn: (req: ClassRequest) => api(`/api/classes/${c.id}`, req),
    onSuccess: () => { ["classes", "class-progress", "assignments", "org-page", "org-people"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })); onClose() },
  })
  return (
    <FormWindow title={`Change ${c.name}`} line="Who is in it, and what is assigned to it, stays." action="Save" busy={change.isPending} error={change.error} onCancel={onClose}
      onSubmit={(v) => change.mutate({ name: v.name, ...(orgs.data && { organizationId: Number(v.organization) }) })}>
      <Label htmlFor="class-name" className="mt-3 mb-1.5 text-small font-semibold">Name</Label>
      <Input id="class-name" name="name" required maxLength={80} autoComplete="off" defaultValue={c.name} />
      {(orgs.data?.some((o) => !o.retired) || c.organizationId > 0) && <>
        <Label htmlFor="class-org" className="mt-3 mb-1.5 text-small font-semibold">Organization</Label>
        <select id="class-org" name="organization" key={orgs.data?.length} className="input" defaultValue={c.organizationId} aria-describedby="class-org-help">
          <option value={0}>None</option>
          {(orgs.data ?? []).filter((o) => !o.retired || o.id === c.organizationId).map((o) => <option key={o.id} value={o.id}>{"\u2003".repeat(o.within.length)}{o.name}</option>)}
        </select>
        <p id="class-org-help" className="mt-1 text-small text-muted">Its Owners can then choose who learns in this Class, besides its Instructors.</p>
      </>}
      <ReadState query={orgs} what="Organizations" />
    </FormWindow>
  )
}

/** Asks before a Class goes, once it is read what is assigned to it. */
function DeleteClass({ id, name, n, onCancel }: { id: number; name: string; n: number; onCancel: () => void }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const read = useClasses()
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
      {n === 0 ? "Nobody is in it." : `Its ${n === 1 ? "member leaves" : `${n} members leave`} it, and no other Class.`}{" "}
      {!assigned ? !read.isError && "Reading what is assigned to it..." : assigned.length ? "What only this Class was assigned no longer reaches them; their Attempts, passes, and Ranges stay." : "Nothing is assigned to it."}
      {emptied > 0 && ` ${emptied === 1 ? "1 Assignment names" : `${emptied} Assignments name`} only this Class and will reach nobody.`}
      {assigned?.some((a) => a.kind === "campaign") && " For another Class, open the Campaign and choose Use again."}
      {del.isError && <p role="alert" className="mt-2 text-danger">{del.error.message}</p>}
    </ConfirmWindow>
  )
}

/** Keep in-flight forms and evidence scoped to one Class when switching. */
export function ClassPage() {
  const id = Number(useParams().id)
  return <ClassWorkspace key={id} id={id} />
}

function ClassWorkspace({ id }: { id: number }) {
  const at = `/teach/classes/${id}`
  const [params, setParams] = useSearchParams()
  const showPeople = params.get("tab") === "people"
  const q = useLive<ClassProgress>(["class-progress", id], `/api/classes/${id}/progress`)
  const classes = useClasses()
  const g = q.isError && q.error instanceof ApiError && [401, 403, 404].includes(q.error.status ?? 0) ? undefined : q.data
  useTrail(g?.name)
  const n = g?.members.length ?? 0
  const mine = classes.data?.find((c) => c.id === id)
  const me = useMe()
  const [inviting, setInviting] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const [deleting, setDeleting] = useState(false)
  return (
    <>
      <PageHeader title={g?.name ?? "Class"} line={g ? `${g.instructors.length ? `Taught by ${taughtBy(g.instructors)}. ` : ""}${n} ${n === 1 ? "member" : "members"}.${mine?.organization ? ` Of ${mine.organization}.` : ""}` : undefined}>
        {classes.isSuccess && classes.data.some((c) => c.id !== id) && <ClassSwitch id={id} classes={classes.data} />}
        {g && n > 0 && <ClassAssign id={id} />}
        {g?.yours && !inviting && (
          <Button variant={n > 0 ? "add" : "primary"} onClick={() => {
            if (!showPeople) setParams({ tab: "people" })
            setInviting(true)
          }}><UserPlus aria-hidden /> Invite people</Button>
        )}
        {g && me?.isAdmin && classes.data && <Button variant="edit" onClick={() => setRenaming(true)}><Pencil aria-hidden /> Change</Button>}
      </PageHeader>
      {classes.isError && <ReadError what="The Class selector" error={classes.error} onRetry={() => classes.refetch()} retrying={classes.isFetching} className="mb-4" />}
      {g?.instructors.length === 0 && <Note tone="warn" className="mb-4">Nobody teaches this Class now. {me?.isAdmin ? "Add an Instructor under People." : "Ask an Admin to add an Instructor."}</Note>}
      {g && renaming && mine && <ChangeForm c={mine} onClose={() => setRenaming(false)} />}
      {g?.yours && inviting && <InviteForm classId={id} onClose={() => setInviting(false)} />}
      {q.isError && <ReadError what="This Class's progress" error={q.error} onRetry={() => q.refetch()} retrying={q.isFetching} stale={!!g} className="mb-4" />}
      {q.isPending && <Loading what="the Class's progress" />}
      {g && <>
        <nav aria-label="Parts of this Class" className="mb-4 flex flex-wrap gap-5 border-b border-line">
          <Link to={at} aria-current={!showPeople ? "page" : undefined} className={classTab(!showPeople)}>Progress</Link>
          <Link to={`${at}?tab=people`} aria-current={showPeople ? "page" : undefined} className={classTab(showPeople)}>People <span className="text-muted">· {plural(n, "learner")}</span></Link>
        </nav>
        {!showPeople && n > 0 && <ClassRoster g={g} />}
        {!n && q.isSuccess && (!showPeople || g.yours) && (
          <EmptyState art="/art/empty-people.png" title="Nobody learns in this Class yet">
            {g.yours ? "Invite people or add someone under People, and their progress shows here." : "An Admin, or an Instructor of the Class, puts people in it."}
          </EmptyState>
        )}
        {showPeople && (g.yours ? <People id={id} name={g.name} instructors={g.instructors} gives={(classes.data?.find((c) => c.id === id)?.assigned ?? []).map((a) => a.kind === "campaign" ? `${a.title}, a Campaign` : a.title)} /> : <ReadOnlyPeople g={g} />)}
        {me?.isAdmin && <Button variant="danger" className="mt-4.5" onClick={() => setDeleting(true)}>Delete Class</Button>}
        {deleting && me?.isAdmin && <DeleteClass id={id} name={g.name} n={n} onCancel={() => setDeleting(false)} />}
      </>}
    </>
  )
}

const classTab = (active: boolean) => `border-b-2 px-1 py-2 text-small hover:text-accent ${active ? "border-accent font-semibold text-accent" : "border-transparent text-muted"}`

function ClassAssign({ id }: { id: number }) {
  const [open, setOpen] = useState(false)
  const menu = useId()
  const root = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const dismiss = (event: Event) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener("pointerdown", dismiss)
    document.addEventListener("focusin", dismiss)
    return () => {
      document.removeEventListener("pointerdown", dismiss)
      document.removeEventListener("focusin", dismiss)
    }
  }, [open])
  const target = `/teach/assignments/new?class=${id}`
  const item = "block rounded-sm px-3 py-2.5 text-ui font-semibold hover:bg-active focus-visible:bg-active"
  return <div ref={root} className="relative max-sm:w-full" onKeyDown={event => {
    if (open && event.key === "Escape") {
      setOpen(false)
      root.current?.querySelector("button")?.focus()
    }
  }}>
    <Button aria-expanded={open} aria-controls={open ? menu : undefined} onClick={() => setOpen(!open)}>
      <Plus aria-hidden /> Assign <ChevronDown aria-hidden />
    </Button>
    {open && <div id={menu} className="absolute z-20 mt-1 w-60 rounded-lg border border-border bg-panel p-1 shadow-lg sm:right-0">
      <Link className={item} to={target}>Course or Range design</Link>
      <Link className={item} to={`${target}&kind=campaign`}>Campaign
        <span className="block text-small font-normal text-muted">A Path, or a sequence of your own</span>
      </Link>
    </div>}
  </div>
}

function ClassSwitch({ id, classes }: { id: number; classes: Class[] }) {
  const [choice, setChoice] = useState("")
  const navigate = useNavigate()
  const destination = classes.find((c) => c.id !== id && String(c.id) === choice)
  return (
    <form className="flex max-w-full flex-wrap items-center gap-2" onSubmit={(e) => {
      e.preventDefault()
      if (destination) navigate(`/teach/classes/${destination.id}`)
    }}>
      <label className="text-small text-muted" htmlFor="switch-class">Switch Class</label>
      <select id="switch-class" className="input w-44 max-w-full" value={destination ? choice : ""} onChange={(e) => setChoice(e.target.value)}>
        <option value="">Choose a Class</option>
        {classes.filter((c) => c.id !== id).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
      </select>
      <Button type="submit" variant="normal" disabled={!destination}>Open</Button>
    </form>
  )
}

type Focus = { key: string; title: string } & ({ kind: "course"; course: ClassCourse } | { kind: "campaign"; campaign: ClassCampaign })

function ClassRoster({ g }: { g: ClassProgress }) {
  const [search, setSearch] = useKept("search", "")
  const [choice, setChoice] = useKept("focus", "")
  const [compare, setCompare] = useKept("compare", false)
  const [missed, setMissed] = useState(false)
  const choices: Focus[] = [
    ...g.campaigns.map((campaign): Focus => ({ key: `campaign:${campaign.id}`, title: campaign.title, kind: "campaign", campaign })),
    ...g.courses.map((course): Focus => ({ key: `course:${course.slug}`, title: course.title, kind: "course", course })),
  ]
  const focus = choices.find((item) => item.key === choice)
    ?? choices.find((item) => item.kind === "campaign" || item.course.assigned)
    ?? choices[0]
  const shown = g.members.filter((m) => found(search, [m.email]))
  return (
    <>
      <FilterLine what="its people" total={g.members.length} shown={shown.length} value={search} onChange={setSearch} />
      {focus && (
        <div className="mb-3 flex flex-wrap items-center gap-2.5">
          <label htmlFor="class-focus" className="sr-only">Course or Campaign</label>
          <select id="class-focus" className="input w-80 max-w-full" value={focus.key} onChange={(e) => { setChoice(e.target.value); setCompare(false); setMissed(false) }}>
            {choices.map((item) => <option key={item.key} value={item.key}>{item.title} · {item.kind === "course" ? "Course" : "Campaign"}</option>)}
          </select>
          <Button variant="normal" onClick={() => { setCompare(!compare); setMissed(false) }}>{compare ? "Return to focus" : "Compare all"}</Button>
          {!compare && focus.kind === "course" && (
            <Button variant="normal" className="sm:ml-auto" aria-expanded={missed} aria-controls={missed ? "class-missed-items" : undefined}
              onClick={() => setMissed(!missed)}>Missed items</Button>
          )}
        </div>
      )}
      {missed && !compare && focus?.kind === "course" && <>
        <ClassMissedItems key={focus.key} slug={focus.course.slug} classId={g.id} />
        <h2 className="section-title mb-2">Class roster · all versions</h2>
      </>}
      {shown.length === 0 ? <p className="text-small text-muted">Nobody matches this filter.</p> : compare || !focus ? (
        <CompareRoster g={g} shown={shown} />
      ) : (
        <FocusedRoster g={g} shown={shown} focus={focus} />
      )}
      {!focus && <p className="mt-3 text-small text-muted">No Course or Campaign is assigned to this Class yet.</p>}
    </>
  )
}

function PortfolioLink({ progress, member }: { progress: CampaignProgress; member: ClassMemberProgress }) {
  return <Link className="block font-semibold text-accent hover:underline" to={`/teach/assignments/${progress.id}?portfolio=${member.id}`}>
    {progress.portfolio === "released" ? "View portfolio" : "Review portfolio"}<span className="sr-only"> for {member.email}</span>
  </Link>
}

function FocusedRoster({ g, shown, focus }: { g: ClassProgress; shown: ClassMemberProgress[]; focus: Focus }) {
  const course = focus.kind === "course" ? focus.course : undefined
  const campaign = focus.kind === "campaign" ? focus.campaign : undefined
  const units = course ? "Required Units" : "Courses"
  const workLink = focus.kind === "course" ? evidenceOf(focus.course.slug) : `/teach/assignments/${focus.campaign.id}`
  return (
    <Table label={`Progress of ${g.name}`} head={["Learner", "Standing", (
      <>{units}<Link to={workLink} className="block text-small font-normal text-accent hover:underline">{focus.title}</Link></>
    ), "Attention", "Next step", "Evidence"]}>
      {shown.map((m) => {
        const s = course && m.courses[course.slug]
        const p = campaign && m.campaigns.find((item) => item.id === campaign.id)
        const next = campaign && p ? campaignNext(p, campaign) : undefined
        const evidence = course && s ? evidenceOf(course.slug, m.id)
          : next?.at?.slug ? evidenceOf(next.at.slug, m.id, next.at.version) : undefined
        return (
          <tr key={m.id}>
            <td className="sm:w-1/4">
              <Who email={m.email} avatar={m.avatar} />
              {m.ranges.length > 0 && <RangeLinks ranges={m.ranges} of={m.email} at={`/teach/classes/${g.id}`} />}
            </td>
            {s || p ? <>
              <Cell label="Standing">{s ? (s.submitsAllowed ? <Badge tone="warn">Waiting for review</Badge> : <StandingBadges s={s} hidePastDue />)
                : next && <Badge tone={next.tone}>{p?.portfolio && next.label === "Not started" ? "No Courses started" : next.label}</Badge>}</Cell>
              <Cell label={units}>{s ? (s.submitsAllowed ? <span>{s.submits ?? 0} of {plural(s.submitsAllowed, "Submit")}</span>
                : <UnitsBar s={s} who={nameOf(m.email)} />) : p && <span>{p.stepsDone}/{p.steps.length} done</span>}</Cell>
              {s?.pastDue || p?.pastDue || p?.portfolio ? <Cell label="Attention">
                {(s?.pastDue || p?.pastDue) && <Badge tone="bad">Past due</Badge>}
                {p?.portfolio && <PortfolioLink progress={p} member={m} />}
              </Cell> : <NoCell />}
              <Cell label="Next step" className="[overflow-wrap:anywhere]">
                {s ? courseNext(s) : next?.text}
              </Cell>
              {evidence ? <Cell label="Evidence">
                <Link className="text-accent hover:underline" to={evidence}>Evidence<span className="sr-only">: open {m.email}'s evidence in {course?.title ?? next?.at?.title}</span></Link>
              </Cell> : <NoCell />}
            </> : <>
              <Cell label="Standing"><span className="text-muted">Not taking it</span></Cell>
              <NoCell /><NoCell /><NoCell /><NoCell />
            </>}
          </tr>
        )
      })}
    </Table>
  )
}

function courseNext(s: CourseStanding) {
  if (s.submitsAllowed) return "Review the Exam"
  if (s.status === "passed") return "Review result"
  if (s.status === "not_started") return "Start the Course"
  return "Check the next required Unit"
}

function CompareRoster({ g, shown }: { g: ClassProgress; shown: ClassMemberProgress[] }) {
  const id = g.id
  const ranged = g.members.some((m) => m.ranges.length)
  return (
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
                  {p.portfolio && <PortfolioLink progress={p} member={m} />}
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
  )
}

function ReadOnlyPeople({ g }: { g: ClassProgress }) {
  const people: { p: Pick<ClassMember, "id" | "email" | "avatar">; xp?: number; role: Role }[] = [
    ...g.instructors.map((p) => ({ p, role: "instructor" as const })),
    ...g.members.map((p) => ({ p, xp: p.xp, role: "learner" as const })),
  ]
  if (!people.length) return <EmptyState small title="Nobody is in this Class yet" />
  return (
    <Table label={`People in ${g.name}`} head={["Person", "Role", "Level"]}>
      {people.map(({ p, xp, role }) => (
        <tr key={`${role}-${p.id}`}>
          <td><Who email={p.email} avatar={p.avatar} /></td>
          <Cell label="Role">{role === "instructor" ? "Instructor" : "Learner"}</Cell>
          {xp !== undefined ? <Cell label="Level">{levelOf(xp)} <span className="text-muted">· {xp} XP</span></Cell> : <NoCell />}
        </tr>
      ))}
    </Table>
  )
}

/** The people of the Class, for whoever chooses them: each learns in it or teaches it, whatever other Classes
 * they are in. */
function People({ id, name, instructors, gives }: { id: number; name: string; instructors: ClassMember[]; gives: string[] }) {
  const people = useQuery({ queryKey: ["people"], queryFn: () => api<Person[]>("/api/people") })
  const [adding, setAdding] = useState<"learners" | "instructor">()
  const learn = useLearn()
  const teach = useTeach(id)
  const all = (people.data ?? []).filter((p) => !p.deleting && !p.lms)
  const teaches = (p: Person) => instructors.some((x) => x.id === p.id)
  const list = [...all.filter(teaches), ...all.filter((p) => p.classIds.includes(id) && !teaches(p))]
  const put = (p: number, role: Role | "out", done?: () => void) => {
    learn.reset(); teach.reset()
    if (role === "instructor") teach.mutate({ personId: p, teaches: true }, { onSuccess: done })
    else if (role === "learner") learn.mutate({ classId: id, personId: p, learns: true })
    else if (instructors.some((x) => x.id === p)) teach.mutate({ personId: p, teaches: false })
    else learn.mutate({ classId: id, personId: p, learns: false })
  }
  const busy = learn.isPending || teach.isPending
  const error = learn.error ?? teach.error
  const staff = { ...people, data: all.filter((p) => mayTeach(p) && !teaches(p)).map((p) => ({ id: p.id, email: p.email, name: p.name, avatar: p.avatar })) } as unknown as UseQueryResult<Pickable[]>
  return (
    <section className="panel mt-4.5 max-w-3xl" aria-labelledby="members-title">
      <h2 id="members-title" className="section-title">People</h2>
      {people.isError && <ReadError what="The people" error={people.error} onRetry={() => people.refetch()} retrying={people.isFetching} className="mb-3" />}
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <p className="min-w-[min(100%,16rem)] flex-1 text-small text-muted">Whoever you add stays in their other Classes too.</p>
        <Button type="button" variant="add" size="sm" onClick={() => setAdding("learners")}><UserPlus aria-hidden /> Add learners</Button>
        <Button type="button" variant="add" size="sm" aria-expanded={adding === "instructor"} onClick={() => setAdding(adding === "instructor" ? undefined : "instructor")}>Add an Instructor</Button>
      </div>
      {adding === "instructor" && <div className="mb-4 border-b border-line pb-4"><PersonFinder query={staff} label="Find an Instructor" action="Have them teach it" busy={busy} onPick={(p) => put(p.id, "instructor", () => setAdding(undefined))} /></div>}
      {error && <Note tone="bad" role="alert" className="mb-3">{error.message}</Note>}
      <ul className="grid gap-1.5" aria-label={`People in ${name}`}>
        {list.map((p) => (
          <li key={p.id} className="flex flex-wrap items-center gap-2.5 border-b border-line pb-1.5 text-small">
            <span className="min-w-[min(100%,12rem)] flex-1"><Who email={p.email} avatar={p.avatar} /></span>
            {mayTeach(p) || teaches(p) ? (
              <select aria-label={`Role of ${p.email}`} value={teaches(p) ? "instructor" : "learner"} disabled={busy} onChange={(e) => put(p.id, e.target.value as Role)} className="input w-36">
                <option value="learner">Learner</option>
                <option value="instructor">Instructor</option>
              </select>
            ) : <span className="w-36 px-3 text-muted">Learner</span>}
            <Button type="button" variant="danger" size="sm" disabled={busy} onClick={() => put(p.id, "out")}>Remove<span className="sr-only"> {p.email}</span></Button>
          </li>
        ))}
      </ul>
      {adding === "learners" && <AddLearners id={id} name={name} gives={gives} onClose={() => setAdding(undefined)} />}
    </section>
  )
}

const CLASS_KEYS = ["people", "classes", "class-progress", "assignments", "pickable", "org-people", "org-page"]

/** Chooses several people for the Class, looks at what that changes, and adds them. */
function AddLearners({ id, name, gives, onClose }: { id: number; name: string; gives: string[]; onClose: () => void }) {
  const people = usePickable()
  const of = useSelection("learners")
  const [looking, setLooking] = useState(false)
  // Whoever learns in it already is shown and says so.
  const query = { ...people, data: people.data?.map((p) => ({ ...p, why: (p.invited ? "" : p.why) || (p.classes.includes(name) ? "Learns in it already" : undefined) })) } as typeof people
  const what = <GivesClass gives={gives} />
  if (looking) return <Review title={`Add to ${name}`} line="Nobody leaves a Class they are in." action="Add" url={`/api/classes/${id}/people`} req={{ do: "learn" }} chosen={of.ids} refresh={CLASS_KEYS} onDone={of.drop} onClose={() => { setLooking(false); onClose() }}>{what}</Review>
  return (
    <Window big title={`Add learners to ${name}`} onClose={onClose}>
      <div className="mt-2">
        <PeoplePicker query={query} selection={of}>
          <div className="mt-4 border-t border-line pt-4">{what}<Button type="button" className="mt-3 w-full" disabled={!of.list.length} onClick={() => setLooking(true)}>See what changes</Button></div>
        </PeoplePicker>
      </div>
    </Window>
  )
}

/** What belonging to the Class gives, and what it does not. */
const GivesClass = ({ gives }: { gives: string[] }) => (
  <div className="text-small">
    <h3 className="part mb-1.5">What joining gives them</h3>
    {gives.length ? <ul className="list-disc pl-5">{gives.map((t) => <li key={t} className="[overflow-wrap:anywhere]">{t}</li>)}</ul> : <p className="text-muted">Nothing is assigned to this Class yet.</p>}
    <p className="mt-2 text-muted">And whatever is assigned to the Class later, for as long as they are in it. A Simulation is different: it keeps the people chosen when it was scheduled, whoever joins or leaves the Class.</p>
  </div>
)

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
