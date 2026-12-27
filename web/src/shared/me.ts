import { useQuery } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Me } from "@/api/types"

/** Who is signed in, undefined until it is read. */
export const useMe = (enabled = true) => useQuery({ enabled, queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
