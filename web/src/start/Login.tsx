import { useQuery, useQueryClient } from "@tanstack/react-query"
import { ShieldCheck } from "lucide-react"
import { useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { LoginRequest, SetupStatus } from "@/api/types"
import { Button } from "@/components/ui"
import { returnTo } from "@/lib/signin"
import { FormPage } from "@/shared/Form"

// What the server's sso_error codes mean; an unknown code shows the generic one.
const SSO_ERRORS: Record<string, string> = {
  "not-allowed": "You have no Guildhall account, and your organization does not create one at sign-in. Ask an Admin to invite you.",
  unverified: "Your identity provider has not verified your email address.",
  "not-linked": "This Guildhall account is not linked to your single sign-on. Sign in with your password, or ask an Admin to allow the link.",
  missing: "Your identity provider did not say who you are: it sent no subject, or no email. Ask the people who run it.",
  disabled: "This account is disabled.",
  failed: "Single sign-on failed. Try again.",
}

export function Login() {
  const setup = useQuery({ queryKey: ["setup"], queryFn: () => api<SetupStatus>("/api/setup") })
  // A failed single sign-on comes back here with the reason.
  const [params] = useSearchParams()
  const code = params.get("sso_error")
  const ssoError = code && (SSO_ERRORS[code] ?? SSO_ERRORS.failed)
  // The page asked for while signed out goes through the provider too, under the same local-only rule.
  const next = returnTo(params.get("next"))
  const qc = useQueryClient()
  return (
    <FormPage
      title="Sign in"
      intro="Sign in with your Guildhall account."
      submit="Sign in"
      fields={[
        { name: "email", label: "Email", type: "email", autoComplete: "username" },
        { name: "password", label: "Password", type: "password", autoComplete: "current-password" },
      ]}
      onSubmit={async (v) => {
        await api("/api/login", { email: v.email, password: v.password } satisfies LoginRequest)
        // Whoever signs in reads afresh: nothing another person's session read stays in this tab.
        qc.removeQueries({ predicate: (q) => q.queryKey[0] !== "me" && q.queryKey[0] !== "setup" })
      }}
      invalidates={["me"]}
      footer={
        <>
          <p className="mt-3.5 text-small text-muted">
            Forgot your password? Ask an Admin for a reset link. If you are the only Admin, make one on the server with <code className="font-mono text-ink">guildhall reset-link</code>.
          </p>
          {setup.data?.sso && <>
            <div className="my-3.5 flex items-center gap-2.5 text-small text-muted before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
              or
            </div>
            {ssoError && (
              <p role="alert" className="mb-3 rounded-md border border-danger bg-panel px-3 py-2 text-small text-ink">
                {ssoError}
              </p>
            )}
            {/* A full page load: the server sends the browser on to the provider. */}
            <Button asChild variant="normal" className="h-11 w-full">
              <a href={next ? `/api/oidc/login?${new URLSearchParams({ next })}` : "/api/oidc/login"}>
                <ShieldCheck aria-hidden /> Continue with SSO
              </a>
            </Button>
          </>}
        </>
      }
    />
  )
}
