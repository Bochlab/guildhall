import { readdirSync, readFileSync, unlinkSync, writeFileSync } from "node:fs"
import path from "node:path"
import { gzipSync } from "node:zlib"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import type { Plugin } from "vite"
import { defineConfig } from "vitest/config"

const dist = path.resolve(import.meta.dirname, "dist")

/** Leaves only the packed form of every file that packs well: Guildhall embeds it and sends it as it is. */
const packed = (): Plugin => ({
  name: "packed",
  apply: "build",
  closeBundle() {
    // Vite empties dist. Keep the tracked placeholder that lets Go embed a fresh checkout.
    writeFileSync(path.join(dist, ".keep"), "")
    for (const f of readdirSync(dist, { recursive: true, encoding: "utf8" })) {
      if (!/\.(js|css|svg|html|wasm)$/.test(f)) continue
      const file = path.join(dist, f)
      writeFileSync(file + ".gz", gzipSync(readFileSync(file), { level: 9 }))
      unlinkSync(file)
    }
  },
})

/** Takes the remote desktop client's WebAssembly out of its script, where it is text that no policy of ours lets a page
 * fetch, and into a file of its own, a third smaller. */
const wasm = (): Plugin => ({
  name: "wasm",
  apply: "build",
  transform(code, id) {
    if (!id.includes("/@devolutions/iron-remote-desktop-rdp/")) return
    const data = /"data:application\/wasm;base64,([^"]+)"/.exec(code)
    if (!data) this.error("iron-remote-desktop-rdp holds no WebAssembly where it was")
    const file = this.emitFile({ type: "asset", name: "desktop.wasm", source: Buffer.from(data[1], "base64") })
    return { code: code.replace(data[0], () => `import.meta.ROLLUP_FILE_URL_${file}`), map: null }
  },
})

const SITES = ["learn", "arena", "teach", "org", "forge", "admin"]
/** To notice when a site grows by accident. It may be raised for a good reason: say it in the pull request. */
const START_KB = 150
/** The packages only the Forge's editor loads. */
const EDITOR = /\/node_modules\/(yaml|@codemirror|@lezer)\//

/** Tiptap and the Markdown bridge load only in the Forge editor or the report writer. */
const WRITER = /\/node_modules\/(@tiptap|node-diff3|prosemirror-[a-z-]+)\//

/** Check lazy editor imports, startup size and site isolation independently. */
const sites = (): Plugin => ({
  name: "sites",
  apply: "build",
  generateBundle(_, bundle) {
    const chunks = Object.values(bundle).filter((c) => c.type === "chunk")
    // What anyone can get to without the editor holds none of its packages.
    const editor = chunks.find((c) => c.moduleIds.some((m) => m.endsWith("/src/sites/forge/edit/Editor.tsx")))
    const writer = chunks.find((c) => c.facadeModuleId?.endsWith("/src/shared/ReportWrite.tsx"))
    if (!editor || !writer) this.error("The Forge and report editor must load separately")
    function checkImports(packages: RegExp, boundaries: string[]) {
      const seen = new Set<string>()
      function reach(file: string) {
        if (seen.has(file)) return
        seen.add(file)
        const chunk = chunks.find((c) => c.fileName === file)
        chunk?.imports.forEach(reach)
        chunk?.dynamicImports.filter((next) => !boundaries.includes(next)).forEach(reach)
      }
      chunks.filter((c) => c.isEntry).forEach((c) => reach(c.fileName))
      return chunks.filter((c) => seen.has(c.fileName)).flatMap((c) => c.moduleIds).find((m) => packages.test(m))
    }
    const heavy = checkImports(EDITOR, [editor.fileName]) ?? checkImports(WRITER, [editor.fileName, writer.fileName])
    if (heavy) this.error(`${heavy} loaded outside its editor`)
    for (const site of SITES) {
      const own = chunks.find((c) => c.facadeModuleId?.endsWith(`/src/sites/${site}/index.tsx`))
      if (!own) this.error(`the site ${site} has no file of its own to load`)
      const start = new Set<string>()
      const add = (f: string) => { if (!start.has(f)) { start.add(f); chunks.find((c) => c.fileName === f)?.imports.forEach(add) } }
      for (const c of [own, ...chunks.filter((c) => c.isEntry)]) add(c.fileName)
      const loaded = chunks.filter((c) => start.has(c.fileName))
      const other = loaded.flatMap((c) => c.moduleIds).find((m) => /\/src\/sites\//.test(m) && !m.includes(`/src/sites/${site}/`))
      if (other) this.error(`the site ${site} loads ${other}`)
      const kb = loaded.reduce((n, c) => n + gzipSync(c.code, { level: 9 }).length, 0) / 1000
      if (kb > START_KB) this.error(`the site ${site} loads ${kb.toFixed(1)} kB of JavaScript to start, over ${START_KB}`)
      this.info(`${site}: ${kb.toFixed(1)} kB of JavaScript to start`)
    }
  },
})

/** Fails the build when a package in it is missing from public/licenses.txt, which every install carries, or when that
 * names the source of another version of noVNC, as its license asks for the source of the one we ship. */
const notices = (): Plugin => ({
  name: "notices",
  apply: "build",
  generateBundle(_, bundle) {
    const file = "public/licenses.txt"
    const text = readFileSync(path.resolve(import.meta.dirname, file), "utf8")
    const named = new Set(text.split(/[\s,()]+/))
    const used = new Set(Object.values(bundle).flatMap((c) => (c.type === "chunk" ? c.moduleIds : []))
      .map((m) => /.*\/node_modules\/((?:@[^/]+\/)?[^/]+)\//.exec(m)?.[1]).filter((p) => p !== undefined))
    const missing = [...used].filter((p) => !named.has(p))
    if (missing.length) this.error(`${file} lacks the license of ${missing.join(", ")}`)
    const { version } = JSON.parse(readFileSync(path.resolve(import.meta.dirname, "node_modules/@novnc/novnc/package.json"), "utf8")) as { version: string }
    if (!text.includes(`https://github.com/novnc/noVNC/tree/v${version},`)) this.error(`${file} does not name the source of noVNC ${version}`)
  },
})

export default defineConfig({
  plugins: [react(), tailwindcss(), wasm(), sites(), notices(), packed()],
  // A site's own files carry its name, so that anyone can see which site a browser loads.
  build: { rolldownOptions: { output: {
    chunkFileNames: (c) => {
      const site = c.moduleIds.map((m) => /\/src\/sites\/(\w+)\//.exec(m)?.[1]).find(Boolean)
      return `assets/${site && site !== c.name ? `${site}.` : ""}[name]-[hash].js`
    },
    // The icons that nearly everything uses are one file. Each in its own costs more than it saves.
    codeSplitting: { groups: [{ name: "icons", test: /\/node_modules\/lucide-react\//, minShareCount: 10 }] },
  } } },
  test: { css: true }, // src/look.test.ts reads the stylesheet
  resolve: { alias: { "@": path.resolve(import.meta.dirname, "src") } },
  // `npm run dev` proxies the API to a local Guildhall on :8080.
  server: { proxy: { "/api": "http://localhost:8080" } },
})
