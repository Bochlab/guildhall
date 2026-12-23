import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { renderToStaticMarkup } from "react-dom/server"
import { expect, test } from "vitest"
import type { LudusLink } from "@/api/types"
import { Fingerprint, LudusConnect, OtherServer, WireGuardAddress } from "./LudusConnect"

const link: LudusLink = {
  url: "https://ludus.test:8080", keyPresent: true, version: "", tier: "", urlFromEnv: false, keyFromEnv: false, endpointFromEnv: false,
  endpoint: "", trustMode: "confirmed", fingerprint: "", newFingerprint: "", otherServer: false, checks: [],
}
const render = (l: LudusLink) => renderToStaticMarkup(
  <QueryClientProvider client={new QueryClient()}><LudusConnect link={l} onDone={() => {}} /><WireGuardAddress link={l} /></QueryClientProvider>,
)

test("the URL, key and WireGuard address are entered on the page", () => {
  const html = render(link)
  expect(html).not.toMatch(/readonly/i)
  expect(html).toMatch(/type="password"[^>]*name="apiKey"|name="apiKey"[^>]*type="password"/)
  expect(html).toContain("Save address")
})

test("what the environment sets is shown as that and cannot be edited", () => {
  const html = render({ ...link, urlFromEnv: true, keyFromEnv: true, endpointFromEnv: true, endpoint: "ludus.test:51820" })
  for (const name of ["LUDUS_URL", "LUDUS_API_KEY", "LUDUS_WIREGUARD_ENDPOINT"]) expect(html).toContain(name)
  expect(html.match(/readonly/gi)).toHaveLength(2)
  expect(html).not.toContain('name="apiKey"')
  expect(html).not.toContain("Save address")
})

test("a fingerprint reads as openssl prints it, in groups that end between bytes", () => {
  const of = Array.from({ length: 32 }, (_, i) => (i * 7 + 16).toString(16).toUpperCase().slice(-2)).join(":")
  const html = renderToStaticMarkup(<Fingerprint of={of} />)
  expect(html.replace(/<[^>]*>/g, "")).toBe(of)
  const groups = [...html.matchAll(/whitespace-nowrap">([^<]*)</g)].map((m) => m[1])
  expect(groups).toHaveLength(8)
  for (const g of groups) expect(g).toMatch(/^([0-9A-F]{2}:){3}[0-9A-F]{2}:?$/)
})

test("giving the old server up is the easy choice only when it no longer answers", () => {
  const other = (answers: boolean, here = false) => renderToStaticMarkup(
    <OtherServer old={{ error: "", code: "other_server", oldURL: "https://old.test:8080", answers, here, ranges: 3, attempts: 1 }} busy={false} onBack={() => {}} onGone={() => {}} />)
  for (const html of [other(true), other(false)]) {
    expect(html).toContain("3 Ranges")
    expect(html).toContain("1 Submit ")
    expect(html).toContain("type: the old server is gone")
    expect(html).toMatch(/<button[^>]*type="submit"[^>]*disabled=""|<button[^>]*disabled=""[^>]*type="submit"/) // nothing typed yet
  }
  expect(other(true)).toMatch(/btn primary[^>]*>.*?Keep the old server.*<details.*oldServerGone/)
  expect(other(false)).not.toContain("<details")
  expect(other(false)).toContain("did not answer just now")
  expect(other(false, true)).toContain("A server answers at that address, but it is not the one Guildhall used")
})
