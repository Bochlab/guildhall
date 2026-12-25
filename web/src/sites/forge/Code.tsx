import { Badge, Note } from "@/components/ui"

/** The code a release brings to the Ludus server. */
export const CodeList = ({ code }: { code: string[] }) => (
  <ul aria-label="New code for the Ludus host" className="grid gap-1 text-small">
    {code.map((c) => <li key={c} className="flex items-start gap-2"><Badge tone="warn">Code</Badge><span className="min-w-0 [overflow-wrap:anywhere]">{c}</span></li>)}
  </ul>
)

/** Ludus holds one role, collection or template of a name, so new code takes the place of a live design's. test: for a test run. */
export const Replaces = ({ of, test }: { of: string[]; test?: boolean }) => of.length > 0 && (
  <Note tone="warn" className="mt-3">
    <p>Ludus holds one copy of each name. This code takes the place of what these run:</p>
    <ul className="my-1 list-disc pl-5">{of.map((x) => <li key={x} className="[overflow-wrap:anywhere]">{x}</li>)}</ul>
    {test && <p>After the test run Guildhall puts a live role or collection back, about a minute after the deploy. A template stays: put the old one back with a new release.</p>}
  </Note>
)
