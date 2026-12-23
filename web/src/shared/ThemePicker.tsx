import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Me, Settings, Theme } from "@/api/types"
import { Note } from "@/components/ui"
import { showTheme } from "./theme"

const THEMES = [["guildhall", "Guildhall"], ["light", "Modern light"], ["dark", "Modern dark"]]

/** The look of the app: a person's own, or with install the one of everybody who chose none. A choice applies at once. */
export function ThemePicker({ chosen, install }: { chosen: string; install?: boolean }) {
  const qc = useQueryClient()
  const pick = useMutation({
    mutationFn: async (theme: string) => {
      if (!install) return api<Theme>("/api/me/theme", { theme } satisfies Theme)
      const now = await api<Settings>("/api/settings")
      await api("/api/settings", { ...now, secondPerson: undefined, theme } satisfies Settings)
      return qc.getQueryData<Me>(["me"])?.theme ? undefined : { theme } // an Admin with a look of their own keeps it
    },
    onSuccess: (now) => { if (now) showTheme(now.theme) },
    onSettled: () => (install ? ["settings", "setup"] : ["me"]).forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
  return (
    <>
      <div role="group" aria-label={install ? "Theme of the install" : "Your theme"} className="grid grid-cols-[repeat(auto-fill,minmax(7rem,1fr))] gap-2">
        {[...(install ? [] : [["", "As your Admin set it"]]), ...THEMES].map(([theme, name]) => (
          <button key={theme} type="button" aria-pressed={chosen === theme} disabled={pick.isPending} onClick={() => pick.mutate(theme)}
            className="grid content-start gap-2 rounded-md border border-border p-2 text-left text-small font-semibold hover:bg-hover aria-pressed:border-accent aria-pressed:bg-active">
            {theme
              ? <span data-theme={theme} aria-hidden className="flex h-12 items-end gap-1.5 rounded border border-border bg-bg p-1.5"><i className="h-full flex-1 rounded-sm border border-line bg-panel" /><i className="h-2.5 w-6 rounded-sm bg-primary" /></span>
              : <span aria-hidden className="h-12 rounded border border-dashed border-border" />}
            {name}
          </button>
        ))}
      </div>
      {pick.isError && <Note tone="bad" role="alert" className="mt-2">{pick.error.message}</Note>}
    </>
  )
}
