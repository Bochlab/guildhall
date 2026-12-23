import { execFileSync } from "node:child_process"
import { mkdtempSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"

/** What the groups share, made once a run: the built UI and the test server's binary, which embeds it. */
export default function setup() {
  const root = new URL("../..", import.meta.url).pathname
  execFileSync("npm", ["run", "build"], { cwd: join(root, "web"), stdio: "inherit" })
  const dir = mkdtempSync(join(tmpdir(), "guildhall-e2e-"))
  process.env.GUILDHALL_E2E_BINARY = join(dir, "server.test")
  execFileSync("go", ["test", "-c", "-o", process.env.GUILDHALL_E2E_BINARY, "./internal/server"], { cwd: root, stdio: "inherit" })
  return () => rmSync(dir, { recursive: true, force: true })
}
