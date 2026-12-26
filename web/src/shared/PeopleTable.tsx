import type { ReactNode } from "react"
import { Link } from "react-router"
import type { Person } from "@/api/types"
import { Avatar, Badge, nameOf, roleOf } from "@/components/ui"
import { levelOf } from "@/lib/level"
import { Cell, NoCell, Table } from "./Listing"

/** Someone in a list: their picture, name and address. to: what a press anywhere in their row opens, which opens says to
 * a screen reader. under: a line below the address. */
export function Who({ email, avatar, name, to, id, opens, under, children }: { email: string; avatar?: string; name?: string; to?: string; id?: string; opens?: string; under?: ReactNode; children?: ReactNode }) {
  const n = name || nameOf(email)
  return (
    <span className="flex items-center gap-2.5">
      <Avatar email={email} avatar={avatar} size={30} />
      <span className="min-w-0 [overflow-wrap:anywhere]">
        <b className="block">{to ? <Link id={id} to={to} className="opens hover:text-accent">{n}{opens && <span className="sr-only">{opens}</span>}</Link> : <span>{n}</span>}{children}</b>
        <span className="block text-muted">{email}</span>
        {under && <span className="block text-muted">{under}</span>}
      </span>
    </span>
  )
}

/** People, one row each, to read. to: where a person's row leads, for who may change them. */
export function PeopleTable({ people, me, className, role, status, to }: {
  people: Person[]; me?: string; className: (p: Person) => string | undefined; role?: (p: Person) => ReactNode; status?: (p: Person) => ReactNode; to?: (p: Person) => string
}) {
  return (
    <Table label="People" head={["Person", "Role", "Classes", "Level", "Status"]}>
      {people.map((p) => {
        const state = status ? status(p) : stateOf(p)
        return (
        <tr key={p.id}>
          <td><Who email={p.email} avatar={p.avatar} name={p.actor} to={to?.(p)}>{p.email === me && <span className="ml-1.5 font-normal text-muted">(you)</span>}</Who></td>
          <Cell label="Role">{role?.(p) ?? (p.lms ? "From another LMS" : roleOf(p))}</Cell>
          {className(p) ? <Cell label="Classes">{className(p)}</Cell> : <NoCell />}
          <Cell label="Level" className="whitespace-nowrap">{levelOf(p.xp)} <span className="text-muted">· {p.xp} XP</span></Cell>
          {state ? <Cell label="Status">{state}</Cell> : <NoCell />}
        </tr>
        )
      })}
    </Table>
  )
}

/** What stands between the person and signing in. Nothing does for most, and then it says nothing. */
export const stateOf = (p: Person) => (p.disabled || p.invited || p.erasing || p.deleting ? (
  <Badge tone={p.disabled ? "bad" : "warn"}>{p.erasing ? "Erasing" : p.deleting ? "Deleting" : p.disabled ? "Disabled" : "Invited"}</Badge>
) : null)
