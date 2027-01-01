# Drawings and the page editor

What React Flow (the drawings) and Tiptap (the page editor) do here, what else they can do, and the rules that came from getting it wrong. For whoever builds pages. What an Author can put in a Course is in the skill [guildhall-course-authoring](../../starter/.agents/skills/guildhall-course-authoring/SKILL.md).

## Links to readings

A Markdown unit link can target a reading that Learn shows in the Course outline. Use the learner response to choose the destination. A page without an activity index (`au`) belongs to the outline. Its versioned link scrolls to and focuses the section. Leave it out of the player's numbered steps. A Sheet or media page may have an index even if its move-on rule is `NotApplicable`. Keep those links in the player. Preserve unknown fragments for page-local references.

## Printing a Sheet

A table can scroll on screen. The paper copy must fit the printable width. Let inline code in table headings and cells wrap at spaces and, for a long identifier, within the word. Keeping a whole command together clipped the last field from a firewall profile query on A4. Reduce the screen spacing between sections on paper to keep short records together. The player test checks the table’s scroll width under print styles. Also check the exported pages for missing fields and awkward page breaks.

## When to draw

Draw when the picture says something that a list cannot: what is joined to what, what may pass, where a person is on a way. Everything else is a list, a table or text, which are faster to read and to use with a keyboard.

- **The drawing says one thing, and nothing covers it.** An arrow's head, a label and the end of a line stay free. No dots, grips or glow on them.
- **Only what helps moves.** One line at most: the step a person is at. It moves for a few seconds, as the page opens. With reduced motion it stands still.
- **A grip shows only where something can be changed**, once for each box and away from the lines. A drawing to read has none.
- **The same is there in words**: the rules under the map, the list in place of the path, the text below a diagram. The list is what a page opens with, unless the drawing is why people come.
- **It fits its page.** It is laid out for the width there is, and the wheel scrolls the page past it. The teams of an Organization can also be dragged, and zoomed with buttons, a pinch or Ctrl and the wheel, as they grow with every team.
- A screenshot decides. Look at line ends and labels at full size, at 390 and 1440 pixels, and at 2560 when the layout is new.

### Ordered Paths and Simulation rosters

A self-paced Path suggests an order. A Campaign enforces it. Put the learning goal, entry knowledge, equipment and known effort above the list and map so both views explain the same choices. Keep version IDs in saved Path links. Match an assigned sequence by its visible ordered releases, even when the name changes. Preserve separate assignment windows.

An author edits one order. Use Move up and Move down with focus following the moved Course, and a read-only preview. Simulation monitoring shows each participant as a card, those who wait for something first, and a read-only machine panel beside them. On narrow screens the machines open in a drawer. Neither task needs graph editing or an additional canvas dependency.

## React Flow

| Drawing | Where | What it uses |
| --- | --- | --- |
| The map of a Range | `web/src/shared/RangeMap.tsx`, places in `layout.ts` | own nodes and edges, labels on edges, VMs inside a VLAN (`parentId`), dragging a VM to a VLAN (`getIntersectingNodes`), drawing a rule |
| The way through a Course, a Campaign or the training of a Work Role | `web/src/shared/PathMap.tsx`, List or Path in `WayView.tsx` | own nodes that are links, one moving line |
| The teams of an Organization | `web/src/sites/org/OrgChart.tsx` | own nodes with the people right there, an arrow from what a team is in, the way to the chosen team lit |
| Who is ready, team by team | `web/src/sites/org/ReadyMap.tsx` | a column for each team as wide as the page allows, the teams in it below, lines in the color of the state |
| The way through a role, on the public site | `site/drawing.jsx`, steps in `site/how-it-works.mjs` | own nodes that are buttons, places for one row or two. It shares `End` with the app, and its look is in `site/drawing.css` and `site/style.css`, as the site has no Tailwind |
| The diagram of a page, while it is written | `web/src/sites/forge/edit/page/DiagramEdit.tsx`, places in `shared/diagramLayout.ts` | pressing a box or a line, drawing a line |

A learner gets a plain SVG (`Diagram.tsx`). Keep its width in rem so a narrow screen preserves the label size. Shrinking the drawing to 80% made 12 px labels less than 10 px. A wide drawing scrolls inside its own keyboard-focusable region. The Sheet fits it to the paper. In forced colors, use the system canvas for boxes and the system text color for lettering, lines and arrowheads.

What to know before you change one:

- **Line ends** are `End` and `Draw` in `web/src/shared/MapHandles.tsx`. An `End` cannot be seen, so the line touches the box. `Draw` is the one grip, and the whole box takes the line.
- **Zoom buttons** are `Zoom` in `web/src/shared/MapZoom.tsx`, apart from the ends as the public site has no buttons of the app.
- All of them are handles of the type `source`, so the canvas needs `connectionMode={ConnectionMode.Loose}`. Without it, lines are missing and nothing says why.
- React Flow lets no press through to a node that cannot be dragged or chosen. `.map .react-flow__node :is(a, button)` in `index.css` gives it back to links and buttons.
- Its own styles stand outside of any CSS layer and win over ours. What `index.css` must override has `!important`, or uses one of its `--xy-` variables.
- The places are computed from the content alone, never stored: the same design always looks the same, and a Course needs no place in its files.
- Nodes are not in the tab order (`nodesFocusable={false}`). The links and buttons in them are.
- It loads with the page that needs it (`lazy`). A site's start may not hold it.
- The small "React Flow" at the corner stays: the library is free, and its makers ask for that.

What else [its examples](https://reactflow.dev/examples) show, and what we made of it:

| It can | For Guildhall |
| --- | --- |
| draw to a whole box, check a new line, delete and reconnect lines | the first is used. Reconnecting would suit firewall rules; the form does it today |
| a toolbar beside a chosen box | worth having in the diagram editor, once boxes have more than two fields |
| animate places when the layout changes | worth having where a person adds a box; not on pages to read |
| collapse and expand branches, contextual zoom, a mini map | for more than about 30 boxes. No drawing here has that many |
| layouts by dagre, elkjs, d3 | our layouts are small and know what a VLAN and a step are. A new kind of graph would be the time to look again |
| undo, copy and paste | the page editor and the YAML already have them for the same text |
| download as a picture | the text of a diagram is what is shared, and a page prints |
| glowing gradient boxes, dots that run along lines | no: they take the eye from what the drawing says |
| free drawing, resizing, turning, lasso | no: what is drawn must be written in a file and read aloud |

Some examples are paid (Pro). Do not copy those.

## Tiptap

The Forge and **Write** in the notebook and Campaign portfolio share the Markdown bridge in `web/src/shared/markdownBridge.ts`. The report writer loads Tiptap on demand, pastes text and preserves unsupported blocks for editing in Markdown. The report preview renders a fixed set of elements. Links, HTML, images and diagrams stay literal so a submission cannot load remote content in Teach.

In the Forge the page is a Markdown file, and the editor writes only what changed ([forge.md](forge.md)). So a feature fits when Markdown can say it and the learner's page draws it.

| In use | |
| --- | --- |
| Blocks | text, two headings, lists, numbered and to-do lists, tips and warnings, commands, code in color, diagrams, tables, quotes, a line, pictures |
| To get them | `/` in an empty line, the bar, paste or drop |
| Link | to an address, or to a unit of the Course as `#` and its key (`web/src/shared/ToUnit.tsx`) |
| On chosen text | a small bar with bold, italic, code, strike-through, link and two sizes of heading |
| Moving | the handle beside a block, or Alt and an arrow key |

| Free, not in use | Why |
| --- | --- |
| `find-and-replace` | useful on a long page. It brings a second regular expression engine; the Markdown view already finds and replaces |
| `file-handler` | pictures come in by paste and drop already |
| `drag-handle` | ours works, and theirs needs the packages for writing together |
| `mathematics` | nobody teaches formulas here yet. It needs a syntax in `CourseMarkdown.tsx` and KaTeX |
| `details` | Markdown has no word for it, and hints are where an answer is folded away |
| `highlight`, `color`, `text-align`, `font-family` | Markdown cannot say it, and every Course would look different |
| `typography` | it changes quotes and hyphens, which breaks what a person copies |
| `table-of-contents`, `unique-id`, `invisible-characters`, `character-count` | no need seen yet |

Comments, tracked changes, versions, import from Word and the AI tools are paid, or need a server of theirs. Guildhall has its own reviews, revisions and [agents](../ai-agents.md).

What to know before you change it:

- A new kind of block needs its Markdown in `bridge.ts`, its look in `blocks.tsx`, and its look for the learner in `CourseMarkdown.tsx`. `bridge.test.ts` then opens and saves every Markdown file of this repository.
- A block with controls of its own (a picture, a diagram) needs `stopEvent`, or ProseMirror takes its presses.
- What is colored in the editor is a decoration, never part of the text (`colors` in `Highlight.tsx`).
- The editor uses decorations to expose heading levels starting at 3 under the panel title. It counts the Markdown levels present in each branch, as the learner's page does. Markdown depth still controls heading size, saved text and clipboard HTML.
- A new package goes in `web/public/licenses.txt`, or the build stops, and has its reason in [architecture.md](architecture.md#dependencies).

Its documentation for agents is at <https://tiptap.dev/docs/llms.txt>, React Flow's at <https://reactflow.dev/llms.txt>.

## Network variants in the Forge

The Network form can preview a seeded address plan for one isolated VLAN. It takes a snapshot of the YAML, chooses a distinct VLAN and draws last octets without replacement. The preview shows the last two octets. Ludus supplies the prefix at deployment. The same original file, VM order and round number reproduce the proposal. Different round numbers can coincide, so compare the previews before using them.

The editor updates the declared addresses and the four supported Windows utilities peer fields in one verified YAML change. It refuses unknown address references, aliases, custom routing and firewall rules. The existing map reads the resulting draft. Linked designs stay read-only. Apply and Undo both require an exact match with the source text they expect. Saving, review, deployment and grading keep their usual boundaries.

Check other files separately for fixed addresses. A round number is public and must never serve as a secret or a graded answer. See the [variant tests](../../web/src/sites/forge/edit/networkVariant.test.ts) and [editor journey](../../web/e2e/editor.e2e.ts).
