import { parseDocument } from "yaml"
import { expect, test } from "vitest"
import { around, keysAt, mistakes, type Schema, valuesAt } from "./schema"

// Written for this test: Ludus's own schema comes from the Ludus server and is never copied here.
const action: Schema = { type: "string", enum: ["ACCEPT", "REJECT"] }
const schema: Schema = {
  type: "object", additionalProperties: false, properties: { ludus: { type: "array", items: { $ref: "#/definitions/VM" } }, network: { type: "object", additionalProperties: false, properties: { inter: action, rules: { type: "array", items: { type: "object", additionalProperties: false, required: ["name", "to"], properties: { name: { type: "string" }, to: { anyOf: [{ type: "integer", minimum: 2, maximum: 255 }, { type: "string", enum: ["public", "all"] }] }, action } } } } } },
  definitions: { VM: {
    type: "object", additionalProperties: false, required: ["vm_name", "ram_gb"], oneOf: [{ required: ["windows"] }, { required: ["linux"] }],
    properties: { vm_name: { type: "string", description: "Its name" }, ram_gb: { type: "number", minimum: 1, maximum: 64 }, linux: { anyOf: [{ type: "boolean" }, { type: "object" }] }, windows: { type: "object", additionalProperties: false, properties: { sysprep: { type: "boolean" } } }, roles: { type: "array", items: { oneOf: [{ type: "string" }, { type: "object", required: ["name"], properties: { name: { type: "string" } } }] } } },
  } },
}
const says = (text: string) => mistakes(parseDocument(text), schema).map((m) => `${text.slice(m.from, m.to)}: ${m.says}${m.meant ? " " + m.meant : ""}`)

test("a range config that Ludus takes has no mistakes, whatever is not known here", () => {
  expect(says("ludus:\n  - {vm_name: a, ram_gb: 2, linux: true, roles: [web, {name: db}]}\n  - vm_name: b\n    ram_gb: 1.5\n    windows: {sysprep: false}\nnetwork:\n  rules:\n    - {name: x, to: public}\n    - {name: y, to: 20}\n")).toEqual([])
  expect(says("ludus:\n  - vm_name: a\n    ram_gb:\n    linux: true\n")).toEqual([]) // the number is still to come
  expect(says("a: &a {ram_gb: 2}\nludus:\n  - {<<: *a, vm_name: a, linux: true}\n")).toEqual(['a: A range config has no "a".'])
})

test("a mistake is named at its place, with the word that was meant", () => {
  expect(says("ludus:\n  - {vm_name: a, ram_bg: 4, linux: true}\n")).toEqual(['ram_bg: A VM has no "ram_bg". ram_gb'])
  expect(says("ludus:\n  - {vm_name: a, ram_gb: 99, linux: maybe}\n")).toEqual(["99: ram_gb is a number from 1 to 64.", "maybe: linux is true, false or a set of keys."])
  expect(says("ludus:\n  - {vm_name: a, ram_gb: 4}\n")).toEqual(["vm_name: A VM needs one of windows or linux."])
  expect(says("network:\n  inter: accept\n  rules:\n    - {name: x, to: 1}\n")).toEqual(["accept: inter is ACCEPT or REJECT.", "1: to is a whole number from 2 to 255, public or all."])
  expect(says("ludus: 5\n")).toEqual(["5: ludus is a list."])
})

test("what is offered fits the place that is typed at", () => {
  const text = "ludus:\n  - vm_name: a\n    windows:\n      sys\n    ro\nnetwork:\n  rules:\n    - name: x\n      ac".split("\n")
  expect(around(text, 3, 6)).toEqual(["ludus", "*", "windows"])
  expect(around(text, 4, 4)).toEqual(["ludus", "*"])
  expect(around(text, 8, 6)).toEqual(["network", "rules", "*"])
  expect(around(text, 6, 2)).toEqual(["network"])
  expect(around(["ludus:", "- vm_name: a", "- "], 2, 2, true)).toEqual(["ludus", "*"])
  expect(keysAt(schema, ["ludus", "*"]).slice(0, 2)).toEqual([{ word: "vm_name", says: "Its name" }, { word: "ram_gb", says: undefined }])
  expect(keysAt(schema, ["ludus", "*", "roles", "*"]).map((k) => k.word)).toEqual(["name"])
  expect(valuesAt(schema, ["network", "rules", "*", "to"]).map((v) => v.word)).toEqual(["public", "all"])
  expect(valuesAt(schema, ["ludus", "*", "linux"]).map((v) => v.word)).toEqual(["true", "false"])
  expect(keysAt(schema, ["nothing", "there"])).toEqual([])
})

test("a schema that names itself is no endless loop", () => {
  const self: Schema = { definitions: { A: { type: "object", anyOf: [{ $ref: "#/definitions/A" }] } }, $ref: "#/definitions/A" }
  expect(() => mistakes(parseDocument("a: 1\n"), self)).not.toThrow()
})
