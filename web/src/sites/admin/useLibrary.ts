import { useQuery } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { RangeLibrary } from "@/api/types"

export function useLibrary() {
  return useQuery({
    queryKey: ["range-library"], queryFn: () => api<RangeLibrary>("/api/ludus/library"), retry: false,
    refetchInterval: (q) => q.state.data?.items.some((x) => x.build === "building") ? 15_000 : 60_000,
  })
}
