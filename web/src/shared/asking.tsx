import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { RoleDecision } from "@/api/types"
import { Label } from "@/components/ui"
import { FormWindow } from "@/components/Window"
import { titleOf } from "@/lib/roles"

/** A Work Role or certification as far as asking for it goes. */
export type Asked = { id: number; name: string; level: string; revision: number }
type Step = "ask" | "withdraw" | "ask-skillbook" | "withdraw-skillbook" | "submit"

/** What a learner does about a qualification of theirs, on what their page shows of it. */
export function useStep(x: Asked, step: Step, onSuccess?: () => void) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: Partial<RoleDecision>) => api(`/api/learn/roles/${x.id}/${step}`, { reason: "", revision: x.revision, ...v } satisfies RoleDecision),
    onSuccess,
    onSettled: () => qc.invalidateQueries({ queryKey: ["learn-roles"] }),
  })
}

/** Asks for a qualification, or for its Skillbook, with a word to whoever answers. left: what is still to do before it. */
export function AskWindow({ x, step, left, onClose }: { x: Asked; step: "ask" | "ask-skillbook"; left?: string; onClose: () => void }) {
  const ask = useStep(x, step, onClose), book = step === "ask-skillbook"
  return (
    <FormWindow title={book ? `Ask for the Skillbook of ${titleOf(x)}?` : `Ask for ${titleOf(x)}?`} line={<>An Owner or a trainer of it answers. You read the answer here.{left && <> They see what is still to do: {left}.</>}</>} action={book ? "Ask for the Skillbook" : "Ask for it"} busy={ask.isPending} error={ask.error}
      onSubmit={(v) => ask.mutate({ reason: v.reason ?? "" })} onCancel={onClose}>
      <Label htmlFor="why" className="mt-3 mb-1.5 text-small font-semibold">{book ? "A word to them" : "Why you"} <span className="font-normal text-muted">(optional)</span></Label>
      <textarea id="why" name="reason" maxLength={500} rows={3} className="input" />
    </FormWindow>
  )
}
