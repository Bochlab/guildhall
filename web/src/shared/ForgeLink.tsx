import { useQuery } from "@tanstack/react-query"
import { Hammer } from "lucide-react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Me } from "@/api/types"
import { Button } from "@/components/ui"

export const isAuthor = (me?: Me) => !!(me?.isAdmin || me?.isAuthor)

/** The way from a release to its project in the Forge, for who may open it; nothing for anyone else. base: the address of the pages it is on. */
export function ForgeLink({ project, base }: { project?: number; base: string }) {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  if (!project || !isAuthor(me)) return null
  return <Button asChild variant="normal"><Link to={`/forge/projects/${project}`}><Hammer aria-hidden /> {base.startsWith("/forge") ? "Open project" : "Open in the Forge"}</Link></Button>
}
