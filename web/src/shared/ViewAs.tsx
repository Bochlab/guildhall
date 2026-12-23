import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { useNavigate } from "react-router"
import { api } from "@/api/client"
import type { Me } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { mayEnter, ROLE, siteOf } from "@/lib/sites"

/** Works in another role the person has, or in all of them (""), at Learn's home when that role does not open this site.
 * The page has the new role at once, and App then loads it anew. With unsaved work the browser asks about that: whoever
 * stays has the page of the role they switched to, and their work waits in the tab. */
function useViewAs() {
  const qc = useQueryClient(), navigate = useNavigate()
  return useMutation({
    mutationFn: (role: string) => api<Me>("/api/view-as", { role }),
    onSuccess: (me) => {
      if (!mayEnter(me, siteOf(window.location.pathname))) navigate("/")
      qc.setQueryData(["me"], me)
    },
  })
}

/** The role the person works in now, for whoever has more than the learner's. Picking another one asks for a press of
 * Switch, as the arrow keys pick each role on the way to the one meant. */
export function ViewAs({ me }: { me: Me }) {
  const as = useViewAs()
  const [role, setRole] = useState(me.viewAs)
  if (me.roles.length < 2) return null
  return (
    <form className="as" onSubmit={(e) => { e.preventDefault(); as.mutate(role) }}>
      <label htmlFor="view-as">View as</label>
      <select id="view-as" className="input" value={role} onChange={(e) => setRole(e.target.value)}>
        <option value="">All my roles</option>
        {me.roles.map((r) => <option key={r} value={r}>{ROLE[r]}</option>)}
      </select>
      {role !== me.viewAs && <Button variant="normal" size="sm" disabled={as.isPending}>Switch</Button>}
      {as.isError && <span role="alert" className="text-danger">Not changed: {as.error.message}</span>}
    </form>
  )
}

/** For something only role does: the way to it, when the person has that role and works in another. */
export function SwitchTo({ me, role, className }: { me: Me; role: string; className?: string }) {
  const as = useViewAs()
  if (!me.viewAs || me.viewAs === role || !me.roles.includes(role)) return null
  return (
    <div className={className}>
      <Button variant="normal" disabled={as.isPending} onClick={() => as.mutate(role)}>Switch to {ROLE[role]}</Button>
      {as.isError && <Note tone="bad" role="alert" className="mt-2">{as.error.message}</Note>}
    </div>
  )
}
