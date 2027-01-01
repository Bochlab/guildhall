// The pictures of the program in docs/assets: which site of Guildhall each one shows, whose color its frame has.
import { readFileSync } from "node:fs"

const shown = {
  learn: ["ask", "console", "courses", "helped", "home", "map", "notebook", "path", "paths", "preview", "range-panel", "range-start", "range-unit", "rubric", "way"],
  arena: ["scoreboard"],
  teach: ["class", "compare", "help", "portfolio", "simulation"],
  org: ["certify", "examples", "management", "org-home", "person", "qualifications", "readiness", "readiness-board", "readiness-map", "role", "skillbook", "team"],
  forge: ["editor", "goad-design", "learner-view", "range-design", "ready", "variant"],
  admin: ["records", "sources"],
}
export const sites = { learn: "Learn", arena: "Arena", teach: "Teach", org: "Org", forge: "Forge", admin: "Admin" }

/** The site, the width and the height of a picture. One that nobody gave a site fails here: it would have no frame. */
export function picture(name) {
  const site = Object.keys(shown).find((site) => shown[site].includes(name))
  if (!site) throw new Error("site/pictures.mjs does not say which site the picture " + name + " shows")
  const file = readFileSync("docs/assets/" + name + ".webp")
  if (file.toString("latin1", 12, 16) !== "VP8 ") throw new Error(name + ".webp is not a plain WebP")
  return { site, width: file.readUInt16LE(26) & 0x3fff, height: file.readUInt16LE(28) & 0x3fff }
}
