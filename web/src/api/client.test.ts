import { afterEach, describe, expect, it, vi } from "vitest"
import { api, upload } from "./client"

const respond = (status: number, body: string) => vi.stubGlobal("fetch", vi.fn(async () => new Response(status === 204 ? null : body, { status })))

afterEach(() => vi.unstubAllGlobals())

describe("api", () => {
  it("accepts an empty reply, such as 202 Accepted for a destroy", async () => {
    respond(202, "")
    await expect(api("/api/ranges/1/destroy", {})).resolves.toBeUndefined()
  })
  it("parses a JSON reply", async () => {
    respond(200, '{"id":1}')
    await expect(api("/api/ranges/1")).resolves.toEqual({ id: 1 })
  })
  it("throws the server's message on failure", async () => {
    respond(409, '{"error":"already destroying"}')
    await expect(api("/api/ranges/1/destroy", {})).rejects.toThrow("already destroying")
  })
  it("keeps the SSH host key that waits to be confirmed", async () => {
    respond(409, '{"error":"confirm the host key","code":"host_key","hostKey":"SHA256:abc"}')
    await expect(api("/api/forge/sources", {})).rejects.toMatchObject({ code: "host_key", status: 409, body: { hostKey: "SHA256:abc" } })
  })
  it("posts a file as it is", async () => {
    respond(200, "[]")
    const file = new Blob(["zip"])
    await expect(upload("/api/forge/archives", file)).resolves.toEqual([])
    expect(fetch).toHaveBeenCalledWith("/api/forge/archives", { method: "POST", body: file })
  })
})
