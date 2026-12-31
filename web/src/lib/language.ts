const BY_ENDING: Record<string, string> = {
  hcl: "hcl", yml: "yaml", yaml: "yaml", json: "json", sh: "bash", bash: "bash", ps1: "powershell", py: "python", md: "markdown", ini: "ini", conf: "ini", cfg: "ini", toml: "ini",
}

/** What a file is written in, by the end of its name, as the highlighter calls it. Empty for one it does not know. */
export function languageOf(path: string) {
  const end = path.split(".").pop()!.toLowerCase()
  return Object.hasOwn(BY_ENDING, end) ? BY_ENDING[end] : ""
}

/** The lines of a text, each as its pieces with the class of their color. all has the innermost colors first. */
export function inLines(source: string, all: { from: number; to: number; class: string }[]) {
  const at = new Array<string>(source.length).fill("")
  for (const c of all) for (let i = c.from; i < c.to; i++) at[i] ||= c.class
  const out: { text: string; class: string }[][] = [[]]
  for (let i = 0; i < source.length; i++) {
    const line = out.at(-1)!, last = line.at(-1)
    if (source[i] === "\n") out.push([])
    else if (last?.class === at[i]) last.text += source[i]
    else line.push({ text: source[i], class: at[i] })
  }
  return out
}
