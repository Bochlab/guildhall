import { useMutation, useQuery } from "@tanstack/react-query"
import { useParams, useSearchParams } from "react-router"
import { ApiError, api } from "@/api/client"
import type { LMSLaunchLook, LMSLaunchRequest, LMSSession } from "@/api/types"
import { Button, Loading, Note } from "@/components/ui"
import { dropUnsaved, unsavedTitles } from "@/lib/unsaved"
import { SystemPage } from "@/shared/Form"

/**
 * Where another cmi5 LMS sends its learner. What the URL says comes from anyone, so it shows what it would open and does
 * nothing until the person says so: nobody is signed in, or out, by a link alone.
 */
export function LaunchPage() {
  const { release = "", unit = "" } = useParams()
  const [params] = useSearchParams()
  const at = (k: string) => params.get(k) ?? ""
  const req: LMSLaunchRequest = { release, unit, endpoint: at("endpoint"), fetch: at("fetch"), actor: at("actor"), registration: at("registration"), activityId: at("activityId"), replace: false }
  const look = useQuery({ queryKey: ["launch-look", req], queryFn: () => api<LMSLaunchLook>("/api/launched/look", req), staleTime: Infinity })
  const open = useMutation({
    mutationFn: (replace: boolean) => api<LMSSession>("/api/launched", { ...req, replace }),
    // A whole new page in this one's place, so the launch's one-time address leaves the address bar and the history.
    onSuccess: (s) => { dropUnsaved(); sessionStorage.setItem(LAUNCHED, "1"); window.location.replace(unitOf(s)) },
  })
  const asks = open.error instanceof ApiError && open.error.code === "signed_in"
  const l = look.data, unsaved = unsavedTitles()
  if (look.isPending) return <SystemPage title="Opening your Range Unit"><Loading what="the launch" /></SystemPage>
  if (!l) return <SystemPage title="This launch cannot be opened"><Note tone="bad" role="alert" className="mt-2">{look.error?.message}</Note></SystemPage>
  return (
    <SystemPage title={l.unit}>
      <p className="text-small text-muted">A Range Unit of {l.course}. <b className="text-ink">{l.lms}</b> sent you here and gets your result.</p>
      {asks && (
        <Note tone="warn" role="alert" className="mt-3">
          {l.signedIn || "Someone else"} is signed in to Guildhall in this browser. Opening this signs them out here, and signs you in as the learner {l.lms} sent.
          {unsaved.length > 0 && <> It also drops the unsaved changes in this tab: {unsaved.join(", ")}.</>}
        </Note>
      )}
      {open.isError && !asks && <Note tone="bad" role="alert" className="mt-3">{open.error.message}</Note>}
      <Button className="mt-5 h-11 w-full" disabled={open.isPending || open.isSuccess} onClick={() => open.mutate(asks)}>
        {open.isPending || open.isSuccess ? "Opening..." : asks ? "Sign out and open" : "Open"}
      </Button>
    </SystemPage>
  )
}

export const unitOf = (s: LMSSession) => `/courses/${encodeURIComponent(s.slug)}/${encodeURIComponent(s.unit)}`

const LAUNCHED = "guildhall.launched"
/** Whether another LMS opened Guildhall in this tab. */
export const wasLaunched = () => sessionStorage.getItem(LAUNCHED) !== null

/** A launched person's page once their login has ended: Guildhall's own sign-in is not for them. */
export function LaunchOver() {
  return <SystemPage title="Your visit has ended"><p className="text-small text-muted">Open the Range Unit again from your LMS. Your Range is kept for you.</p></SystemPage>
}
