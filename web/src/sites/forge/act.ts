import { useMutation, useQueryClient } from "@tanstack/react-query"

// What two revisions hold never changes, so these reads are never made twice.
const FIXED = ["forge-file", "forge-compare"]

/** Something done in the Forge: whatever came of it, every page that shows its outcome reads again. */
export function useForgeAct<V, T>(run: (v: V) => Promise<T>, onSuccess?: (t: T, v: V) => void) {
  const qc = useQueryClient()
  return useMutation({ mutationFn: run, onSuccess, onSettled: () => qc.invalidateQueries({ predicate: (q) => !FIXED.includes(String(q.queryKey[0])) }) })
}
