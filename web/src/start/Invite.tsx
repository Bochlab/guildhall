import { api } from "@/api/client"
import type { AcceptInviteRequest } from "@/api/types"
import { FormPage } from "@/shared/Form"

/** Where an invite link lands: the token is in the fragment, so it never reaches a server log. */
export function Invite() {
  return (
    <FormPage
      title="Welcome to Guildhall"
      intro="Choose a password to finish your account. You start as a learner."
      submit="Set password"
      fields={PASSWORD}
      onSubmit={(v) => take("/api/invite/accept", v.password)}
      invalidates={["me"]}
    />
  )
}

/** Where a reset link lands, whoever is signed in: someone can forget their password while a login of theirs still works. */
export function Reset() {
  return (
    <FormPage
      title="Set a new password"
      intro="This signs you out everywhere else. Your roles, your Classes and your results stay."
      submit="Set password"
      fields={PASSWORD}
      onSubmit={async (v) => {
        await take("/api/reset/accept", v.password)
        // A full page load: nothing of a login that was here before stays in the tab.
        window.location.replace("/")
      }}
      invalidates={[]}
    />
  )
}

const PASSWORD = [{ name: "password", label: "Password", type: "password", autoComplete: "new-password", hint: "At least 12 characters." }]

const take = (path: string, password: string) => api(path, { token: window.location.hash.slice(1), password } satisfies AcceptInviteRequest)
