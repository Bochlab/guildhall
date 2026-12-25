// "@" stands for unchanged lines left out of a diff.
// n is the number of a line that is there now, once numbered.
export type DiffLine = { op: " " | "-" | "+" | "@"; text: string; n?: number }

const MAX_CELLS = 4e6

/** A line diff of before and after. */
export function lineDiff(before: string, after: string, most = MAX_CELLS): DiffLine[] {
  const a = before.replace(/\n$/, "").split("\n")
  const b = after.replace(/\n$/, "").split("\n")
  const same = (lines: string[]): DiffLine[] => lines.map((text) => ({ op: " ", text }))
  let start = 0, end = 0
  while (start < a.length && start < b.length && a[start] === b[start]) start++
  while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++
  return [...same(a.slice(0, start)), ...between(a.slice(start, a.length - end), b.slice(start, b.length - end), most), ...same(a.slice(a.length - end))]
}

/** The lines between the first and the last change, by longest common subsequence; past most cells, which would hold the
 * browser up, every old line and then every new one. */
function between(a: string[], b: string[], most: number): DiffLine[] {
  if (a.length * b.length > most) return [...a.map((text): DiffLine => ({ op: "-", text })), ...b.map((text): DiffLine => ({ op: "+", text }))]
  // lcs[i][j]: length of the longest common subsequence of a[i:] and b[j:]
  const lcs = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0))
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--) lcs[i][j] = a[i] === b[j] ? lcs[i + 1][j + 1] + 1 : Math.max(lcs[i + 1][j], lcs[i][j + 1])
  const out: DiffLine[] = []
  let i = 0, j = 0
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) out.push({ op: " ", text: a[i++] }), j++
    else if (i < a.length && (j === b.length || lcs[i + 1][j] >= lcs[i][j + 1])) out.push({ op: "-", text: a[i++] })
    else out.push({ op: "+", text: b[j++] })
  }
  return out
}

/** The diff with the number each line has in the text it is now. */
export function numbered(lines: DiffLine[]): DiffLine[] {
  let n = 0
  return lines.map((l) => (l.op === "-" ? l : { ...l, n: ++n }))
}

/** The diff with only n unchanged lines kept around each change; each run left out becomes one "@" line. */
export function withContext(lines: DiffLine[], n = 3): DiffLine[] {
  const near = lines.map(() => false)
  lines.forEach((l, i) => {
    if (l.op !== " ") for (let j = Math.max(0, i - n); j <= Math.min(lines.length - 1, i + n); j++) near[j] = true
  })
  const out: DiffLine[] = []
  for (let i = 0; i < lines.length; ) {
    if (near[i]) { out.push(lines[i++]); continue }
    let j = i
    while (j < lines.length && !near[j]) j++
    out.push({ op: "@", text: `${j - i} unchanged line${j - i === 1 ? "" : "s"}` })
    i = j
  }
  return out
}
