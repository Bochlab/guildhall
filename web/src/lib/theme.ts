import type { Blueprint, Usage } from "@/api/types"

/** A Blueprint's look on its card: banner art, the hue behind it, and the category label. */
export type Theme = { banner: string; hue: Hue; label: string }
type Hue = "blue" | "vio" | "teal" | "gold" | "hot" | "gray"

// First match wins, so a domain lab with a Kali box reads as Active Directory.
const THEMES: { tags: string[]; template?: RegExp; theme: Theme }[] = [
  { tags: ["active-directory", "ad", "kerberos", "adcs"], theme: { banner: "ad", hue: "blue", label: "Active Directory" } },
  { tags: ["web", "sqli", "xss", "owasp"], theme: { banner: "web", hue: "vio", label: "Web" } },
  { tags: ["blue-team", "soc", "detection", "forensics", "elastic", "dfir"], theme: { banner: "blue", hue: "teal", label: "Blue team" } },
  { tags: ["red-team", "c2", "pivoting"], theme: { banner: "red", hue: "hot", label: "Red team" } },
  { tags: ["kali"], template: /kali/i, theme: { banner: "kali", hue: "vio", label: "Kali" } },
  { tags: ["windows"], template: /^win/i, theme: { banner: "windows", hue: "blue", label: "Windows" } },
  { tags: ["linux"], theme: { banner: "linux", hue: "gold", label: "Linux" } },
  { tags: ["network", "smb", "router"], theme: { banner: "network", hue: "teal", label: "Network" } },
].map((t) => ({ ...t, theme: { ...t.theme, banner: `/art/banner-${t.theme.banner}.png`, hue: t.theme.hue as Hue } }))

const GENERIC: Theme = { banner: "/art/banner-generic.png", hue: "gray", label: "Range" }

/** The category shared by Course and Range design tags. */
export function themeForTags(tags: string[]): Theme | undefined {
  const lower = tags.map((tag) => tag.toLowerCase())
  return THEMES.find((entry) => entry.tags.some((tag) => lower.includes(tag)))?.theme
}

/** themeOf picks a Blueprint's card art from its tags, then from its VM templates. */
export function themeOf(b: Pick<Blueprint, "tags"> & { vms: { template: string }[] }): Theme {
  return (
    themeForTags(b.tags) ??
    THEMES.find((t) => t.template && b.vms.some((v) => t.template!.test(v.template)))?.theme ??
    GENERIC
  )
}

/** shortHost drops the Range ID that comes before every hostname: the {{ range_id }} of a config, and in a Range (live) what
 * Guildhall put there, r and five characters. */
export const shortHost = (hostname: string, live = false) => hostname.replace(live ? /^r[a-z0-9]{5}-/ : /^\{\{\s*range_id\s*\}\}-/, "")

/** launchBlock says why Guildhall would refuse to launch b now, or "" when it would not. Each limit counts only while it is on. */
export function launchBlock(b: Blueprint, u: Usage | undefined) {
  if (!u) return ""
  if (u.rangeLimit && u.rangesUsed >= u.rangeLimit) return "No free slot: destroy one of your Ranges first."
  if (u.serverBudgetGB && b.ramGB > u.serverBudgetGB) return `This needs ${b.ramGB} GB, more than the whole Server Budget of ${u.serverBudgetGB} GB, so it could never start.`
  return ""
}

/** launchWait says why a launch of b would wait in the Launch Queue now, or "" when it would start at once. */
export function launchWait(b: Blueprint, u: Usage | undefined) {
  if (!u?.serverBudgetGB || b.ramGB <= freeGB(u)) return ""
  return `The server is full: this needs ${b.ramGB} GB and ${freeGB(u)} GB is free, so it waits in the Launch Queue and starts by itself.`
}

/** freeGB is how much of the Server Budget is left, to a tenth of a GB. */
export const freeGB = (u: Usage) => Math.max(0, Math.round((u.serverBudgetGB - u.ramUsedGB) * 10) / 10)
