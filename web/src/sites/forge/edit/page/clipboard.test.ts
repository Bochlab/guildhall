import { getSchema } from "@tiptap/core"
import type { Node } from "@tiptap/pm/model"
import { Transform } from "@tiptap/pm/transform"
import { expect, test } from "vitest"
import { blocks } from "./blocks"
import { open, save } from "./bridge"
import { taken } from "./clipboard"

const schema = getSchema(blocks)
const p = (text = "x", marks?: object[]) => ({ type: "paragraph", content: [{ type: "text", text, marks }] })
const of = (type: string, content: object[], attrs?: object) => ({ type, attrs, content })
const nest = (type: string, deep: number) => { let n: object = p(); for (let i = 0; i < deep; i++) n = of(type, [n]); return n }
const take = (content: object[], openStart = 0, openEnd = 0) => taken(JSON.stringify({ content, openStart, openEnd }), schema)
const table = (attrs: object) => of("table", [of("tableRow", [of("tableHeader", [p()], attrs)])])

test("blocks that a page can hold are taken, whole or cut off", () => {
  for (const [content, start, end] of [
    [[p("one"), of("alert", [p()], { kind: "WARNING" }), of("alert", [p()], { kind: "note" })]], [[of("bulletList", [of("listItem", [p()])])], 3, 3], [[of("bulletList", [of("listItem", [p()])]), p()], 3, 1],
    [[nest("blockquote", 40)]], [[table({ align: "right" })]], [[of("orderedList", [of("listItem", [p()])], { start: 0 })]], [[of("taskList", [of("taskItem", [p()], { checked: true })])]],
    [[p("here", [{ type: "link", attrs: { href: "https://example.org", title: "A site" } }])]], [[{ type: "raw", attrs: { source: "<!-- x -->" } }]],
  ] as [object[], number?, number?][]) expect(take(content, start, end), JSON.stringify(content)).not.toBeNull()
})

test("blocks that a page cannot hold are not", () => {
  for (const [content, start, end] of [
    // In the wrong place, or cut deeper than they go
    [[of("bulletList", [p()])]], [[of("bulletList", [p()])], 1, 1], [[of("blockquote", [of("listItem", [p()])])]], [[p()], 9, 9], [[p()], -1, -1], [[p()], 0.5, 0.5],
    // So deep that saving would fail or take seconds
    [[nest("blockquote", 1800)]], [[nest("blockquote", 1800)], 1800, 1800], [[nest("alert", 1000)]], [[nest("blockquote", 60)]],
    // With settings that no page has
    [[table({ colspan: 20_000_000 })]], [[table({ colspan: 20_000_000 })], 4, 4], [[table({ rowspan: 2 })]], [[of("alert", [p("secret")], { kind: "sr-only" })]], [[of("alert", [p()], { kind: "NOTE]\n\nhidden" })]],
    [[of("orderedList", [of("listItem", [p()])], { start: 1.5 })]], [[of("orderedList", [of("listItem", [p()])], { start: 1e308 })]], [[of("taskList", [of("taskItem", [p()], { checked: "no" })])]], [[of("heading", [{ type: "text", text: "x" }], { level: 7 })]], [[{ type: "raw", attrs: { source: { evil: 1 } } }]],
    [[p("here", [{ type: "link", attrs: { href: 5 } }])]], [[p("here", [{ type: "link", attrs: { href: 5 } }])], 1, 1],
    // With marks where none go
    [[of("bulletList", [{ ...of("listItem", [p()]), marks: [{ type: "bold" }] }])], 1, 1], [[of("codeBlock", [{ type: "text", text: "x", marks: [{ type: "bold" }] }])], 1, 1],
  ] as [object[], number?, number?][]) expect(take(content, start, end), JSON.stringify(content).slice(0, 200)).toBeNull()
  for (const data of ["", "[", "null", "{}", "5"]) expect(taken(data, schema)).toBeNull()
})

test("the deepest blocks that are taken still save at once", () => {
  const read = open("Start.\n", schema), into = new Transform(read.doc)
  into.replace(0, 0, take([nest("alert", 48)])!)
  const from = performance.now()
  expect(save(into.doc as Node, read)).toContain("> x")
  expect(performance.now() - from).toBeLessThan(500)
})
