import type { ReleaseStop } from "@/api/types"
import { Badge, Note } from "@/components/ui"
import { plural } from "@/lib/course"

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

/** The Scenarios on the release that is live, which a new one ends. */
export const Stops = ({ of }: { of: ReleaseStop[] }) => of.length > 0 && (
  <Note tone="warn" className="mt-3">
    <p><b>{of.length === 1 ? "A Scenario stops" : `${of.length} Scenarios stop`} being available.</b> {of.length === 1 ? "It uses" : "They use"} the release that this one replaces. Make a revision of {of.length === 1 ? "it" : "each"} under Scenarios afterwards.</p>
    <ul aria-label="Scenarios that stop" className="mt-1 list-disc pl-5">{of.map((x) => (
      <li key={x.id} className="[overflow-wrap:anywhere]">{x.name}
        {(x.trains || x.waiting > 0) && <span className="block text-small">{x.trains && "The training of a Work Role has it. "}{x.waiting > 0 && `${plural(x.waiting, "Simulation")} of it did not end yet and can start no Range then.`}</span>}
      </li>
    ))}</ul>
  </Note>
)
