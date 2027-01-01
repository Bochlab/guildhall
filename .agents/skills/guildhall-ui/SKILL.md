---
name: guildhall-ui
description: Guildhall's look and the parts that make it. Use when adding, changing or reviewing anything a person sees in web/ - a page, button, badge, header, table, bar, field, code block, drawing or banner.
---

# Guildhall UI

Every page is made of the same parts, so that six sites look like one app. The contract is [docs/dev/design/README.md](../../../docs/dev/design/README.md): read it before you write markup. This page only says where things are and in what order to work.

## Work in this order

1. Look at the parts: `npm --prefix web run gallery` opens a page with all of them, drawn by the real code. No server is needed.
2. Take the part that fits from the table. Never copy its classes into a page.
3. When none fits, change the shared part or add one, and put it in the gallery (`web/src/gallery/Gallery.tsx`) and the contract in the same pull request. Then every page gets it.
4. Run `scripts/test.sh web look.test`. It reads the source in under a second and names the file and line that drifted.
5. Look at the page at 390, 1440 and 2560 pixels wide.

## Which part

| You need | Take | From `web/src/` |
| --- | --- | --- |
| A button | `Button`: `add` green, `edit` gold, `danger` red, one `primary` for the page's next step, `normal` or `plain` for what only opens or closes | `components/ui.tsx` |
| A state in a word | `Badge`, `StatusBadge` | `components/ui.tsx`, `components/more.tsx` |
| A page's title | `PageHeader` | `components/ui.tsx` |
| A heading below it | `.section-title`, `.part`, `.name` | `index.css` |
| How far something is | `Bar`, with its `kind` | `components/ui.tsx`, `lib/bar.ts` |
| What happened when, to choose a time from | `TimeChart`, `TimeLegend` | `shared/TimeChart.tsx` |
| Places to fill: ready, on the way, nobody yet | `Places`, `Ring` for a sum, `State` for a word, `Legend` once | `sites/org/ready.tsx` |
| The way through a Work Role, and how far somebody is | `Steps`, `Training`, `HowFar`, `StageBadge`; `Sections`, `Asks`, `SignedBy` for line items | `shared/Standing.tsx` |
| A few numbers side by side | `Stats`; a number may lead to its list | `components/more.tsx` |
| One of a few ways to go on, each with what it means | `Choice` in a fieldset | `components/more.tsx` |
| The same things shown in another way, such as a list or a drawing | `Views` | `components/more.tsx` |
| What few need of a page or a card | `More`; the one main button stays beside it | `components/more.tsx` |
| The top of a page about one thing, with its picture | `Hero` | `shared/Art.tsx` |
| A card somebody has to look at, or one that is out | `.panel.waits`, `.panel.off` | `index.css` |
| A table | `Table`, `Cell`; `nums` and `num` for a number; `Mailed` around words that may hold an email address | `shared/Listing.tsx` |
| A long list | `Listing`, `FilterLine`, `ShowMore` | `shared/Listing.tsx` |
| A field, a search | `Label`, `Input`, `.input`, `SearchBox` | `components/ui.tsx`, `shared/SearchBox.tsx` |
| Long writing | `ReportEditor` | `shared/ReportEditor.tsx` |
| Code, a review of files | `Highlight` with `languageOf`, `Changes` | `shared/`, `lib/language.ts` |
| A window | `Window`, `FormWindow`, `ConfirmWindow` | `components/Window.tsx` |
| One thing done to people of an Organization | `useSeveral` with `Outcome` at one press; `Review` first when it takes something away | `sites/org/change.tsx`, `shared/Review.tsx` |
| People | `Avatar`, `FaceOf`, `Stacked` for several in one line, `PeoplePicker`, `PersonFinder` | `components/ui.tsx`, `shared/Picker.tsx` |
| A read that waits, failed or is empty | `ReadState`, `ReadError`, `Loading`, `EmptyState` | `components/ui.tsx` |
| A drawing | `OrgChart`, `PathMap`, `NetworkMap` as examples, on React Flow | [docs/dev/rich-ui.md](../../../docs/dev/rich-ui.md) |
| Cards that people look through, with art | the grid `SMALL_CARDS` and `QualificationArt`; one grid, with filters in place of a heading per group | `shared/Art.tsx` |
| Somebody else's screen, live | `SeatScreen` | `sites/teach/SeatScreen.tsx` |
| A banner, an avatar, other art | `BlueprintArt`, `CourseArt` | `shared/Art.tsx`; the files are in `web/public/art` |
| New art | the skill `guildhall-art` | `starter/.agents/skills/guildhall-art` |

Colors, sizes of text and fonts are tokens at the head of `web/src/index.css`. A page takes them by name (`text-muted`, `bg-panel`, `text-small`) and names none of its own.

## In a review

Name each part that a change draws by hand although a shared one exists, each color that stands without its word, and each rule of the contract that the change leaves without saying why.
