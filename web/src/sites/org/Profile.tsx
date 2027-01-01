import { Award, Crown, IdCard } from "lucide-react"
import { Link, useParams } from "react-router"
import { ApiError } from "@/api/client"
import type { OrgProfile, ProfileRole } from "@/api/types"
import { Avatar, Badge, Button, EmptyState, Loading, nameOf, Note, PageHeader, ReadError } from "@/components/ui"
import { QualificationArt, SMALL_CARDS } from "@/shared/Art"
import { useLive } from "@/shared/live"
import { useMe } from "@/shared/me"
import { HowFar } from "@/shared/Standing"
import { useTrail } from "@/shared/trail"
import { Managed } from "./Managed"
import { below, KIND, Level, qualificationPath, runsOne, useOrg, wayPath } from "./parts"

/** Somebody in short, for everybody in the Organization: where they are and which qualifications they have. How far they are
 * in one shows to them and to whoever decides in it. Whoever runs an Organization they are in changes all of it here. */
export function Profile() {
  const { person } = useParams()
  const read = useLive<OrgProfile>(["org-profile", String(person)], `/api/org/people/${person}/profile`), p = read.data
  const me = useMe(), runs = runsOne(me), site = useOrg(runs)
  const mine = site.data?.organizations.filter((o) => o.owner) ?? [], tops = mine.filter((o) => !mine.some((x) => x.id === o.parentId) && below(mine, o).some((x) => p?.places.some((t) => t.id === x.id)))
  useTrail(p && nameOf(p.email, p.name))
  if (read.error instanceof ApiError && read.error.status === 404) return <><h1 className="mb-4.5">Profile</h1><EmptyState title="Nobody here has this profile" action={<Button asChild variant="normal"><Link to="/org">Org</Link></Button>}>They are in no Organization of yours, or no longer.</EmptyState></>
  return (
    <>
      {read.isPending && <><h1 className="mb-4.5">Profile</h1><Loading what="the profile" /></>}
      {read.isError && <ReadError what="The profile" error={read.error} onRetry={() => read.refetch()} retrying={read.isFetching} stale={!!p} className="mb-4" />}
      {p && (runs && site.isPending ? <Loading what="the profile" /> : site.data && tops.length ? <Managed key={p.id} p={p} site={site.data} tops={tops} own={me?.email === p.email} head={<Avatar email={p.email} avatar={p.avatar} size={76} />} /> : <One p={p} />)}
    </>
  )
}

function One({ p }: { p: OrgProfile }) {
  const own = useMe()?.email === p.email, name = nameOf(p.email, p.name)
  const roles = p.roles.filter((r) => r.kind === "role"), certifications = p.roles.filter((r) => r.kind === "certification")
  // How far they are in it where whoever looks may read that, else who has it.
  const to = (r: ProfileRole) => (own ? `/qualifications/${r.id}` : r.opens && r.standing ? wayPath(r.id, p.id) : qualificationPath(r.id))
  return (
    <>
      <div className="mb-5 flex flex-wrap items-center gap-4">
        <Avatar email={p.email} avatar={p.avatar} size={76} />
        <div className="min-w-0 flex-[1_1_16rem] [&>div]:mb-0"><PageHeader title={name} line={<span className="flex flex-wrap items-center gap-2 [overflow-wrap:anywhere]">{p.email}{own && <Badge tone="info">You</Badge>}{p.disabled && <Badge tone="bad">Disabled</Badge>}</span>} /></div>
        {own && <Button asChild variant="normal"><Link to="/learning">Your Portfolio</Link></Button>}
      </div>
      {own && p.roles.length > 0 && <Note tone="info" className="mb-5">Everybody in the Organization sees your teams and qualifications. How far you are is read by you and by whoever trains you or runs the Organization.</Note>}
      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_minmax(17rem,22rem)]">
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-6">
          <Cards id="work-roles" title="Work Roles" list={roles} to={to} name={name} none="No Work Role yet." />
          {certifications.length > 0 && <Cards id="certifications" title="Certifications" list={certifications} to={to} name={name} none="" />}
        </div>
        <section className="panel max-xl:order-first" aria-labelledby="teams">
          <h2 id="teams" className="section-title">Teams</h2>
          {p.places.length ? (
            <ul className="grid gap-3">{p.places.map((t) => (
              <li key={t.id} className="[overflow-wrap:anywhere]">
                <span className="flex flex-wrap items-center gap-2"><b className="name">{t.name}</b>{t.owner && <Badge tone="info"><Crown aria-hidden /> Owner</Badge>}</span>
                {t.within.length > 0 && <span className="block text-small text-muted">{t.within.join(" / ")}</span>}
              </li>
            ))}</ul>
          ) : <p className="text-small text-muted">No team.</p>}
        </section>
      </div>
    </>
  )
}

function Cards({ id, title, list, to, name, none }: { id: string; title: string; list: ProfileRole[]; to: (r: ProfileRole) => string; name: string; none: string }) {
  return (
    <section aria-labelledby={id}>
      <h2 id={id} className="section-title mb-3">{title} <span className="count">{list.length}</span></h2>
      {list.length ? <ul className={SMALL_CARDS}>{list.map((r) => <Card key={r.id} r={r} to={to(r)} name={name} />)}</ul> : <p className="panel none">{none}</p>}
    </section>
  )
}

/** One qualification of theirs. */
function Card({ r, to, name }: { r: ProfileRole; to: string; name: string }) {
  const Icon = r.kind === "certification" ? Award : IdCard
  return (
    <li className="flex">
      <article className="bp">
        <QualificationArt q={r} under={r.category || r.organization} />
        <div className="flex flex-1 flex-col gap-2 p-3 [overflow-wrap:anywhere]">
          <h3 className="name"><Link to={to} className="opens">{r.name}</Link></h3>
          <p className="-mt-1.5 flex items-center gap-1.5 text-count text-muted"><Icon aria-hidden className={`size-3.5 flex-none ${r.kind === "certification" ? "text-gold" : ""}`} /><span className="min-w-0 truncate" title={r.organization}>{KIND[r.kind]}{r.category && ` of ${r.organization}`}</span></p>
          {r.level && <p><Level name={r.level} rank={r.rank} of={r.steps} /></p>}
          {r.standing && <div className="mt-auto pt-1"><HowFar s={r.standing} of={`${name}, ${r.name}`} /></div>}
        </div>
      </article>
    </li>
  )
}
