import { Editor } from "@tiptap/core"
import { DOMSerializer, type Node } from "@tiptap/pm/model"
import { EditorState } from "@tiptap/pm/state"
import { DecorationSet } from "@tiptap/pm/view"
import { expect, test } from "vitest"
import { blocks } from "./blocks"
import { open, save } from "./bridge"

const editor = new Editor({ element: null, extensions: blocks, content: { type: "doc", content: [{ type: "paragraph" }] } })
const { schema } = editor
const plugins = editor.extensionManager.plugins
const stateFor = (doc: Node) => EditorState.create({ doc, plugins })

function expectOutline(state: EditorState, levels: number[]) {
  const decorations = state.plugins.flatMap((plugin) => {
    const decorations = plugin.props.decorations?.call(plugin, state)
    return decorations instanceof DecorationSet ? decorations.find() : []
  }).sort((a, b) => a.from - b.from)
  const headings: { from: number; to: number; type: { attrs: object } }[] = []
  state.doc.descendants((node, from) => {
    if (node.type.name === "heading") {
      headings.push({ from, to: from + node.nodeSize, type: { attrs: { "aria-level": String(levels[headings.length]) } } })
    }
  })
  expect(headings).toHaveLength(levels.length)
  expect(decorations).toMatchObject(headings)
}

test("the Forge outline starts under the panel title, skips absent depths and caps at six", () => {
  const text = "## Prepare\n\n> ### Run\n\n#### Verify\n\n##### Review\n\n###### Finish\n\n## Next\n\n#### Report\n"
  const page = open(text, schema)
  expectOutline(stateFor(page.doc), [3, 4, 5, 6, 6, 3, 4])
  expect(save(page.doc, page)).toBe(text)

  const serialize = DOMSerializer.nodesFromSchema(schema).heading
  expect(serialize(page.doc.child(0))).toEqual(["h5", { "data-level": 2 }, 0])
  expect(serialize(page.doc.child(4))).toEqual(["h6", { "data-level": 6 }, 0])
})

test("changing a heading recalculates the accessible levels of later headings", () => {
  const text = "## Prepare\n\n### Run\n\n## Finish\n"
  const page = open(text, schema)
  const initial = stateFor(page.doc)
  expectOutline(initial, [3, 4, 3])

  const changed = initial.apply(initial.tr.setNodeAttribute(0, "level", 1))
  expectOutline(changed, [3, 4, 4])
  expect(save(changed.doc, page)).toBe(text.replace("## Prepare", "# Prepare"))
})
