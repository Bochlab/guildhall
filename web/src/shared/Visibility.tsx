import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Check } from "lucide-react"
import { api } from "@/api/client"
import type { Visibility } from "@/api/types"

/** A Course's or Range design's Visibility, the same for every version of slug: Public, everyone may take or launch it;
 * Private, only staff and those it is assigned to. */
export function VisibilitySwitch({ url, isPublic, slug, noun, privateOnly, readOnly, onRefused }: { url: string; isPublic: boolean; slug: string; noun: "Course" | "Range design"; privateOnly?: boolean; readOnly?: boolean; onRefused?: (why: string) => void }) {
  const qc = useQueryClient()
  const set = useMutation({
    mutationFn: (pub: boolean) => api(url, { public: pub } satisfies Visibility),
    onError: (e) => onRefused?.(e.message),
    onSettled: () => qc.invalidateQueries(), // a refusal says how it stands now too
  })
  const verb = noun === "Course" ? "take" : "launch"
  return (
    <section aria-labelledby="visibility" className="panel mb-4.5">
      <h2 id="visibility" className="section-title mb-2">Visibility</h2>
      <div role="group" aria-label="Visibility" className="mb-2 flex w-fit overflow-hidden rounded-[5px] border">
        {[true, false].map((pub) => (
          <button key={String(pub)} type="button" aria-pressed={isPublic === pub} disabled={readOnly || set.isPending || (pub && privateOnly && !isPublic)} onClick={() => isPublic !== pub && set.mutate(pub)}
            className={`flex items-center gap-1.5 px-3 py-1.5 text-small ${isPublic === pub ? "bg-active text-accent" : "bg-control text-muted hover:text-ink"}`}>
            {isPublic === pub && <Check className="size-3.5" aria-hidden />}{pub ? "Public" : "Private"}
          </button>
        ))}
      </div>
      <p className="text-small text-muted">
        {isPublic ? `Everyone sees and may ${verb} its Approved version.` : `Only Instructors, Admins, and the people it is assigned to see it.`} It holds for every version of {slug}.
        {privateOnly && " An Exam is always Private."}
        {readOnly && ` ${noun === "Course" ? "Only an Admin" : "Only an Instructor or an Admin"} changes a ${noun}'s Visibility.`}
      </p>
      {set.isError && <p role="alert" className="mt-1 text-danger">{set.error.message}</p>}
    </section>
  )
}

/** The settings a version kept as history shows, as text: they hold for every version and change on the current one. */
export function HistorySettings({ items }: { items: [string, string][] }) {
  return (
    <p className="mb-4 text-small text-muted">
      {items.map(([k, v]) => <span key={k} className="mr-3">{k}: <span className="text-ink">{v}</span></span>)}
      <span className="block text-small">These hold for every version; change them on the current version.</span>
    </p>
  )
}
