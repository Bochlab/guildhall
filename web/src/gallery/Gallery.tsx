import { Check, Clock, List, Network, Pencil, Plus, Trash2, UserPlus, X } from "lucide-react"
import { type ReactNode, useState } from "react"
import type { ChartPerson, ChartTeam, Pipeline, ReadyLine, Standing } from "@/api/types"
import { CheckRow, Choice, CopyButton, More, RankFilter, Stats, StatusBadge, Views } from "@/components/more"
import { Avatar, AVATARS, Badge, Bar, Button, EmptyState, Input, Label, Loading, Note, PageHeader, RankGem, ReadError } from "@/components/ui"
import { ConfirmWindow, FormWindow } from "@/components/Window"
import { RANKS } from "@/lib/course"
import { Hero, SMALL_CARDS } from "@/shared/Art"
import Changes from "@/shared/Changes"
import Highlight from "@/shared/Highlight"
import { Cell, NoCell, Table } from "@/shared/Listing"
import PathMap from "@/shared/PathMap"
import { FaceOf, Stacked } from "@/shared/Picker"
import { SearchBox } from "@/shared/SearchBox"
import { HowFar, Steps, stepsOf, Training } from "@/shared/Standing"
import { TimeChart, TimeLegend } from "@/shared/TimeChart"
import OrgChart from "@/sites/org/OrgChart"
import { Certified, Level, RoleCard } from "@/sites/org/parts"
import { Legend, Places, Ring, State, sumOf } from "@/sites/org/ready"

const TRAINING: Pipeline = { pathId: 1, path: "First weeks", hidden: false, steps: [
  { kind: "course", slug: "linux-basics", title: "Linux basics", status: "passed", at: "2026-12-04T10:00:00Z" }, { kind: "course", title: "Triage a host", status: "in_progress" }, { kind: "simulation", title: "First look around", status: "not_started" },
] }
const standing = (stage: string, more: Partial<Standing>): Standing => ({ stage, skillbook: "closed", done: 3, steps: 3, signed: 0, items: 12, version: 1, ...more })
const STANDINGS: [string, Standing][] = [
  ["Omar Haddad", standing("training", { done: 1 })], ["Maya Lindholm", standing("signing", { skillbook: "open", signed: 7, qualifiedAt: "2026-12-10T10:00:00Z" })],
  ["Theo Marsh", standing("submitted", { skillbook: "submitted", signed: 12 })], ["Olive Grant", standing("certified", { skillbook: "certified", signed: 12, certifiedAt: "2026-12-20T10:00:00Z" })],
]
const DAYS = [4, 9, 7, 2, 0, 0, 11, 8, 26, 12, 9, 3, 1, 14].map((ok, i) => ({ at: `2026-12-${String(i + 8).padStart(2, "0")}T00:00:00Z`, ok, denied: i === 8 ? 31 : i % 3, failed: i === 9 ? 2 : 0 }))
const READY: ReadyLine = { roleId: 1, role: 0, training: 1, qualified: 0, signing: 1, submitted: 0, certified: 3, ready: 3, own: 6, needs: 6, missing: 3, coming: 2 }

/** A family of parts: what it is, where it comes from and the rule in one line. The whole contract is docs/dev/design/README.md. */
function Family({ id, title, from, rule, children }: { id: string; title: string; from: string; rule: ReactNode; children: ReactNode }) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="mb-10">
      <h2 id={`${id}-title`} className="section-title mb-2">{title}</h2>
      <p className="mb-1 max-w-[80ch] text-muted">{rule}</p>
      <p className="mb-4 font-mono text-small text-muted">{from}</p>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-5">{children}</div>
    </section>
  )
}

/** One way a part looks, with its name in the code. */
const One = ({ name, children }: { name: string; children: ReactNode }) => (
  <div className="flex flex-col items-start gap-1.5">{children}<code className="text-count text-muted">{name}</code></div>
)
const Row = ({ children }: { children: ReactNode }) => <div className="flex flex-wrap items-end gap-x-7 gap-y-4">{children}</div>

const SURFACES = ["bg", "panel", "control", "hover", "active", "window", "bar", "line", "border"]
const INKS = ["ink", "muted", "accent", "primary", "green", "gold", "danger", "blue", "violet", "pink", "orange"]
const SITES = [["learn", "Learn"], ["arena", "Arena"], ["teach", "Teach"], ["org", "Org"], ["forge", "Forge"], ["admin", "Admin"]]
const SIZES = [["text-title font-display", "A page's title"], ["text-lead", "A line that leads"], ["text-read", "A lesson to read"], ["text-body", "What most pages say"], ["text-ui", "A button or a label"], ["text-small", "A hint or a detail"], ["text-count", "A count or a tag"]]
const BANNERS = ["blue", "certified", "domain", "engineer", "forensics", "generic", "host", "intel", "kali", "lead", "linux", "network", "red", "role", "web", "windows"]
const EMPTY = ["blueprints", "deps", "people", "ranges", "search"]

const LEVELS = ["Basic", "Senior", "Master"].map((name, i) => ({ id: i + 1, name }))
const people = ["Amara Osei", "Chen Li", "Dana Reyes", "Elif Kaya", "Farid Nasser", "Grace Kim"].map((name, i): ChartPerson & { teams: []; classes: [] } => ({
  id: i + 1, name, email: `${name.split(" ")[0].toLowerCase()}@example.com`, avatar: AVATARS[i * 2], owner: i === 0, invited: i === 5, teams: [], classes: [],
  roles: [...(i % 5 ? [{ id: 9, kind: "role", name: "Host Analyst", level: LEVELS[i % 3].name, rank: i % 3 + 1 }] : []), ...(i === 2 ? [{ id: 10, kind: "certification", name: "Team Lead", level: "", rank: 0 }] : [])],
}))
const team = (id: number, parentId: number, name: string, count: number, right: ChartPerson[]): ChartTeam => ({
  id, parentId, name, within: parentId ? ["Harbor Security"] : [], description: "", owner: true, edits: true, retired: false, people: count, here: right.length, levels: LEVELS, owners: right.filter((p) => p.owner), right,
  roles: [{ id, name: "Host Analyst", level: "Basic", description: "", category: "", kind: "role", archived: false, people: count, asking: 0, trainers: 1 }],
})
const teams = [team(1, 0, "Harbor Security", 6, people.slice(0, 1)), team(2, 1, "Day Watch", 2, people.slice(1, 3)), team(3, 1, "Night Watch", 2, people.slice(3, 5)), team(4, 1, "Red Team", 1, people.slice(5))]

const SCRIPT = `#!/bin/sh
# Who signed in on this machine today?
since=$(date +%F)
for user in $(cut -d: -f1 /etc/passwd); do
  last -s "$since" "$user" | grep -v "^$"
done
`
const file = (text: string) => ({ text, size: text.length, sha256: "", hidden: "" })

function Buttons() {
  const [open, setOpen] = useState<"form" | "confirm">()
  return (
    <>
      <Row>
        <One name={'variant="primary"'}><Button type="button"><Check aria-hidden /> Save changes</Button></One>
        <One name={'variant="add"'}><Button type="button" variant="add"><Plus aria-hidden /> Add team</Button></One>
        <One name={'variant="edit"'}><Button type="button" variant="edit"><Pencil aria-hidden /> Edit</Button></One>
        <One name={'variant="danger"'}><Button type="button" variant="danger"><Trash2 aria-hidden /> Retire</Button></One>
        <One name={'variant="normal"'}><Button type="button" variant="normal">Open</Button></One>
        <One name={'variant="plain"'}><Button type="button" variant="plain">Cancel</Button></One>
        <One name="disabled"><Button type="button" disabled>Save changes</Button></One>
      </Row>
      <Row>
        <One name={'size="sm", in a table'}><span className="flex gap-1.5"><Button type="button" variant="add" size="sm"><Plus aria-hidden /> Team</Button><Button type="button" variant="edit" size="sm"><Pencil aria-hidden /> Edit</Button><Button type="button" variant="danger" size="sm"><Trash2 aria-hidden /> Retire</Button></span></One>
        <One name={'size="icon-sm", with its word for a reader'}><Button type="button" variant="danger" size="icon-sm"><X aria-hidden /><span className="sr-only">Take out Dana Reyes</span></Button></One>
        <One name="CopyButton"><CopyButton text="guildhall version" /></One>
        <One name="More, for what few need"><More><Button type="button" variant="plain">Bring in files</Button><Button type="button" variant="plain">Authoring instructions</Button></More></One>
        <One name="FormWindow"><Button type="button" variant="add" onClick={() => setOpen("form")}><UserPlus aria-hidden /> Show a form</Button></One>
        <One name="ConfirmWindow"><Button type="button" variant="normal" onClick={() => setOpen("confirm")}>Show a question</Button></One>
      </Row>
      {open === "form" && <FormWindow title="New team" line="It belongs to Harbor Security." action="Add team" onSubmit={() => setOpen(undefined)} onCancel={() => setOpen(undefined)}><Label htmlFor="team" className="mt-3 mb-1.5">Name</Label><Input id="team" name="team" placeholder="Day Watch" /></FormWindow>}
      {open === "confirm" && <ConfirmWindow title="Retire Day Watch?" action="Retire" onConfirm={() => setOpen(undefined)} onCancel={() => setOpen(undefined)}>Its people stay in Harbor Security. You can bring it back.</ConfirmWindow>}
    </>
  )
}

const SHOWN_AS = { list: [List, "List"], map: [Network, "Team map"] } as const
function Fields() {
  const [search, setSearch] = useState(""), [rank, setRank] = useState(""), [way, setWay] = useState("add"), [view, setView] = useState<keyof typeof SHOWN_AS>("list")
  return (
    <div className="panel grid gap-4 md:grid-cols-2">
      <div><Label htmlFor="g-name" className="mb-1.5">Name</Label><Input id="g-name" placeholder="Day Watch" /></div>
      <div><Label htmlFor="g-level" className="mb-1.5">Proficiency</Label><select id="g-level" className="input"><option>Basic</option><option>Senior</option><option>Master</option></select></div>
      <div className="md:col-span-2"><Label htmlFor="g-why" className="mb-1.5">Reason <span className="font-normal text-muted">(optional)</span></Label><textarea id="g-why" rows={3} className="input" /></div>
      <div><p className="mb-1.5 text-ui font-semibold">Search</p><SearchBox label="Search people" value={search} onChange={setSearch} /></div>
      <Label className="self-end pb-2"><input type="checkbox" defaultChecked className="size-4" /> Trainer of this qualification</Label>
      <div className="md:col-span-2"><RankFilter ranks={RANKS.slice(0, 4)} counts={{ E: 4, D: 3, C: 2, B: 1 }} total={10} value={rank} onChange={setRank} /></div>
      <fieldset className="grid gap-2 sm:grid-cols-2 md:col-span-2"><legend className="mb-1.5 text-ui font-semibold">Choice, where each way needs a word</legend>
        <Choice name="g-way" title="Add only" checked={way === "add"} onPick={() => setWay("add")}>Nothing starts.</Choice>
        <Choice name="g-way" title="Add and deploy" checked={way === "deploy"} onPick={() => setWay("deploy")}>2 more Ranges start now.</Choice>
      </fieldset>
      <div className="md:col-span-2"><p className="mb-1.5 text-ui font-semibold">Views, the same things shown another way</p><div className="flex"><Views all={SHOWN_AS} on={view} onPick={setView} /></div></div>
    </div>
  )
}

const FAMILIES: [string, string][] = [["colors", "Colors"], ["text", "Text"], ["headings", "Headings"], ["buttons", "Buttons"], ["states", "States"], ["bars", "Bars"], ["fields", "Fields"], ["tables", "Tables"], ["code", "Code"], ["drawings", "Drawings"], ["people", "People"], ["art", "Banners and art"], ["answers", "Waiting, failing, empty"]]

export function Gallery() {
  return (
    <main className="parts mx-auto max-w-[90rem] px-5 py-8">
      <PageHeader title="Guildhall's parts" line="Drawn by the parts that the pages use. Take one from here before you make one." />
      <nav aria-label="Parts" className="mb-8 flex flex-wrap gap-2">{FAMILIES.map(([id, title]) => <a key={id} href={`#${id}`} className="chip">{title}</a>)}</nav>

      <Family id="colors" title="Colors" from="web/src/index.css, the first :root block" rule="Only the head of index.css names a color. A page takes one by its name: bg-panel, text-muted, text-green.">
        <div className="grid grid-cols-[repeat(auto-fill,minmax(8.5rem,1fr))] gap-3">{[...SURFACES, ...INKS].map((c) => <div key={c} className="overflow-hidden rounded-lg border border-line"><div className="h-12" style={{ background: `var(--${c})` }} /><code className="block bg-panel px-2.5 py-1.5 text-small">{c}</code></div>)}</div>
        <Row>{SITES.map(([site, name]) => <span key={site} data-site={site} className="flex items-center gap-2 font-semibold"><i className="size-3.5 rounded-sm bg-site" />{name}</span>)}</Row>
      </Family>

      <Family id="text" title="Text" from="web/src/index.css, @theme; web/src/fonts" rule="Seven sizes, in rem. Chakra Petch for titles, Inter for the rest, JetBrains Mono for what somebody types or copies.">
        <div className="panel grid gap-2.5">{SIZES.map(([size, says]) => <p key={size} className="flex flex-wrap items-baseline gap-x-4"><span className={size}>{says}</span><code className="text-count text-muted">{size}</code></p>)}<p className="flex flex-wrap items-baseline gap-x-4"><span className="font-mono text-ui">ssh kali@192.0.2.10</span><code className="text-count text-muted">font-mono</code></p></div>
      </Family>

      <Family id="headings" title="Headings" from="PageHeader; .section-title, .part, .name" rule="Four levels, each with its own mark. The mark comes with the part, so a heading is never bare.">
        <div className="panel grid gap-5">
          <div><PageHeader title="Case review" line="A page's title has the bright bar." /></div>
          <h3 className="section-title">A section has the diamond and the line</h3>
          <h4 className="part">A part has the thin bar</h4>
          <h4 className="name">The name of a thing in a list has none</h4>
        </div>
      </Family>

      <Family id="buttons" title="Buttons" from="Button in web/src/components/ui.tsx; windows in Window.tsx" rule="The color says what it does: green adds or approves, gold changes, red ends, takes away or declines. One gradient button on a page: its next step."><Buttons /></Family>

      <Family id="states" title="States" from="Badge, Note and RankGem in ui.tsx; StatusBadge and CheckRow in more.tsx" rule="Green is done, gold needs a look or is under way, red went wrong, gray is over or not begun, blue only tells. The word always stands with it.">
        <Row>
          <One name='tone="ok"'><Badge tone="ok"><Check aria-hidden /> Published</Badge></One>
          <One name='tone="warn"'><Badge tone="warn"><Clock aria-hidden /> In progress</Badge></One>
          <One name='tone="bad"'><Badge tone="bad"><X aria-hidden /> Failed</Badge></One>
          <One name='tone="dim"'><Badge tone="dim">Retired</Badge></One>
          <One name='tone="info"'><Badge tone="info">Linked</Badge></One>
          <One name="StatusBadge"><span className="flex gap-2"><StatusBadge status="approved" /><StatusBadge status="candidate" /><StatusBadge status="retired" /></span></One>
        </Row>
        <Row>{RANKS.map((r) => <One key={r} name={r}><RankGem rank={r} /></One>)}</Row>
        <div className="grid gap-2.5 md:grid-cols-2"><Note tone="ok">The Course is published.</Note><Note tone="warn">Two seats wait for a Range.</Note><Note tone="bad">Ludus refused the Range.</Note><Note tone="info">Your trainer sees this.</Note></div>
        <div className="grid gap-2.5 md:grid-cols-2"><One name="panel waits, for a card somebody has to look at"><div className="panel waits w-full">Omar Haddad has been quiet for 8 days.</div></One><One name="panel off, for one that is out of it"><div className="panel off w-full">Maya Lindholm was taken out.</div></One></div>
        <ul className="chk panel text-small"><CheckRow state="ok" name="Database" value="Current" /><CheckRow state="warn" name="Storage" value="82% used" /><CheckRow state="fail" name="Ludus" value="No answer" /></ul>
      </Family>

      <Family id="bars" title="Bars and numbers" from="Bar in ui.tsx; its colors in web/src/lib/bar.ts; Stats in more.tsx; TimeChart in web/src/shared/TimeChart.tsx" rule="A bar that counts toward done is red below 40%, gold from there and green from 90%. Where more is worse it turns round. The number stands beside it.">
        <div className="panel grid gap-3.5">
          {[["Host Analyst, Basic", 2, 10, "done"], ["Network Analyst, Basic", 6, 10, "done"], ["Linux Triage", 10, 10, "done"], ["Server RAM", 58, 64, "load"], ["XP to the next Level", 260, 400, "xp"]].map(([label, value, max, kind]) => (
            <div key={label} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1.5 text-small"><span>{label}</span><span>{value} of {max}</span><Bar label={String(label)} value={Number(value)} max={Number(max)} kind={kind as "done" | "load" | "xp"} className="col-span-2" /></div>
          ))}
        </div>
        <Row>{LEVELS.map((l, i) => <One key={l.id} name={i ? "" : "Level, how far somebody is in a Work Role"}><Level name={l.name} rank={i + 1} of={LEVELS.length} /></One>)}<One name="Certified, what comes on top of it"><Certified list={people[2].roles.slice(1)} /></One></Row>
        <div className="max-w-md"><One name="Stats, a few numbers side by side"><div className="w-full"><Stats of={[[4, "VMs"], ["18 GB", "RAM"], [3, "Courses"]]} /></div></One></div>
        <One name="TimeChart, what happened when"><div className="grid w-full gap-2"><TimeLegend /><TimeChart label="Events over time" bars={DAYS} step={86400} onPick={() => {}} /></div></One>
      </Family>

      <Family id="fields" title="Fields" from="Input and Label in ui.tsx; .input; SearchBox; RankFilter, Choice and Views in more.tsx" rule="A border, a label over it and an accented focus. Long writing gets the page editor (ReportEditor), not a bare box."><Fields /></Family>

      <Family id="tables" title="Tables" from="Table, Cell and NoCell in web/src/shared/Listing.tsx" rule="A number stands in the middle under its heading (nums, num). A phone shows each row as a card. A name in a list starts with a capital in each word.">
        <Table label="Teams" head={["Team", "People", "Lead", null]} nums={["People"]}>
          {teams.map((t, i) => <tr key={t.id}><td><b>{t.name}</b></td><Cell label="People" num><b className="font-display text-lead text-green">{t.people}</b></Cell>{i < 3 ? <Cell label="Lead"><FaceOf p={people[i]} /></Cell> : <NoCell />}
            <td><span className="flex justify-end gap-1.5 whitespace-nowrap max-sm:justify-start"><Button type="button" variant="edit" size="sm"><Pencil aria-hidden /> Edit<span className="sr-only"> {t.name}</span></Button><Button type="button" variant="danger" size="sm"><Trash2 aria-hidden /> Retire<span className="sr-only"> {t.name}</span></Button></span></td></tr>)}
        </Table>
      </Family>

      <Family id="code" title="Code" from="Highlight, Changes and CourseMarkdown in web/src/shared; web/src/lib/language.ts" rule="Code has the colors of its language, also in a review, where a changed line shows by its sign and its edge.">
        <div className="source-code"><pre className="input h-auto overflow-auto font-mono text-small"><Highlight source={SCRIPT} language="bash" /></pre></div>
        <Changes changes={[{ path: "collect.sh", before: file(SCRIPT), after: file(SCRIPT.replace("today?", "since midnight?").replace("done\n", "done | sort -u\n")) }]} />
      </Family>

      <Family id="drawings" title="Drawings" from="OrgChart in web/src/sites/org; PathMap, NetworkMap and Diagram in web/src/shared; docs/dev/rich-ui.md" rule="React Flow, with arrows that say which way, and nothing over an arrowhead. What a drawing says is on the page in words, too.">
        <OrgChart all={teams} root={teams[0]} on={2} pick={() => {}} />
        <PathMap label="The way through a Course" stops={[{ key: "a", title: "Read the case", says: "Page", kind: "page", state: "done" }, { key: "b", title: "Check yourself", says: "Quiz", kind: "quiz", state: "done" }, { key: "c", title: "Triage the host", says: "Range Unit", kind: "range", state: "here" }, { key: "d", title: "Write the report", says: "Page", kind: "page", state: "locked" }]} />
      </Family>

      <Family id="way" title="The way through a Work Role" from="Steps, Training and HowFar in web/src/shared/Standing.tsx; Places, Ring and State in web/src/sites/org/ready.tsx" rule="The same words and colors in Learn and in Org. Where somebody is has the accent, what is done the check.">
        <Steps label="The way to Host Analyst" steps={stepsOf(TRAINING, 12, STANDINGS[1][1])} />
        <div className="panel"><Training p={TRAINING} person /></div>
        <div className="grid gap-4 md:grid-cols-4">{STANDINGS.map(([name, s]) => <One key={name} name={name}><HowFar s={s} of={name} /></One>)}</div>
        <Row><One name="Places, one block for each that is needed"><div className="grid w-80 max-w-full gap-2.5"><Places s={sumOf([READY])} tall label="Night Watch" /><Legend /></div></One><One name="Ring, the same as a sum"><Ring s={sumOf([READY])} size={4.5}><b className="font-display text-lead">3</b></Ring></One><One name="State, the same in a word"><State s={sumOf([READY])} /></One></Row>
      </Family>

      <Family id="people" title="People" from="Avatar in ui.tsx; FaceOf, Stacked, PeoplePicker and PersonFinder in web/src/shared/Picker.tsx; web/public/art/avatars" rule="Somebody shows with their picture and name. Whoever chooses people gets the one picker.">
        <div className="grid gap-4 md:grid-cols-3">{people.slice(0, 3).map((p) => <FaceOf key={p.id} p={p} />)}</div>
        <One name="Stacked, for several in one line with their names"><span className="flex items-center gap-2.5"><Stacked who={people} /><span><b>Amara Osei</b>, <b>Chen Li</b> and 4 more</span></span></One>
        <div className="flex flex-wrap gap-2.5">{AVATARS.map((a) => <span key={a} title={a}><Avatar email="" avatar={a} size={44} /></span>)}</div>
      </Family>

      <Family id="art" title="Banners and art" from="web/public/art; BlueprintArt, CourseArt, QualificationArt, SMALL_CARDS and Hero in web/src/shared/Art.tsx" rule={<>16-bit pixel art on its own night. Hero heads a page or a list with one thing that comes first. Make more with the <code>guildhall-art</code> skill, so that it matches.</>}>
        <Hero src="/art/banner-blue.png"><div className="flex gap-2"><Badge tone="ok">Live</Badge></div><h3 className="name">Night Watch</h3><p>Find out what the visitor did before they return.</p><div><Button type="button" variant="normal">Open</Button></div></Hero>
        <div className="grid grid-cols-[repeat(auto-fill,minmax(17rem,1fr))] gap-4">{BANNERS.map((b) => <figure key={b}><img src={`/art/banner-${b}.png`} alt="" className="pixelated w-full rounded-lg border border-line" /><figcaption className="mt-1 font-mono text-count text-muted">banner-{b}.png</figcaption></figure>)}</div>
        <ul className={SMALL_CARDS} aria-label="Qualifications">{[["Host Analyst", "Blue Team", "role"], ["Penetration Tester", "Red Team", "role"], ["Team Lead", "Red Team", "certification"]].map(([name, category, kind], i) => <RoleCard key={name} under={category} answers={i < 2} levels={(i < 2 ? LEVELS : [{ id: 9, name: "" }]).map((l, n) => ({ ...teams[0].roles[0], id: i * 10 + l.id, name, category, kind, level: l.name, people: 4 - n, asking: i + n ? 0 : 1, description: "What somebody with it does, in a sentence or two." }))} />)}</ul>
        <Row>{EMPTY.map((e) => <One key={e} name={`empty-${e}.png`}><img src={`/art/empty-${e}.png`} alt="" className="pixelated size-24" /></One>)}</Row>
      </Family>

      <Family id="answers" title="Waiting, failing, empty" from="Loading, ReadError, ReadState and EmptyState in ui.tsx" rule="A list that is on its way, failed or is empty says which. A failure offers Retry and is never shown as empty.">
        <Loading what="the people" />
        <ReadError what="The people" error={new Error("Guildhall does not answer.")} onRetry={() => {}} />
        <EmptyState art="/art/empty-people.png" title="Nobody is in Day Watch yet" action={<Button type="button" variant="add"><UserPlus aria-hidden /> Invite people</Button>}>Invite people, or add somebody from the Organization.</EmptyState>
        <EmptyState small title="No people match this filter" />
      </Family>
    </main>
  )
}
