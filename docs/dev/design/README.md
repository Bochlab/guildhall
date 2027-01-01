# Guildhall's look

This page is the contract for every page of the UI: people and agents build to it, and `web/src/look.test.ts` and `checkAll` in `web/e2e/check.ts` fail on what can be measured. A better idea changes this page and the shared part in the same pull request, so that every page gets it.

**See all the parts first**: `npm --prefix web run gallery` opens one page with every button, badge, heading, bar, field, table, drawing and banner. The parts of the app draw it, so it is never out of date, and no build ships it. A new shared part goes on it. Agents get the same way in from the skill [`guildhall-ui`](../../../.agents/skills/guildhall-ui/SKILL.md).

![The buttons, states and bars in the gallery](parts.webp)

One guild hall with six doors, always on top: Learn, Arena, Teach, Org, Forge and Admin. The menu at the left has the pages of the one you are in. The parts are the same everywhere; a site differs in its menu, its color and what its home shows first. Everything is in [`web/src/index.css`](../../../web/src/index.css) (tokens and classes) and `web/src/components` (the parts).

| | |
|---|---|
| ![Sign-in](sign-in.webp) Sign-in | ![Learn's home](../../assets/home.webp) Learn's home |
| ![The preview of a Course](../../assets/preview.webp) The preview of a Course | ![A Range Unit](../../assets/range-start.webp) A Range Unit |
| ![A CTF in the Arena](../../assets/scoreboard.webp) A CTF in the Arena | ![A Class in Teach](../../assets/class.webp) A Class in Teach |
| ![Home of an Organization](../../assets/org-home.webp) Home of an Organization | ![Readiness in Org](../../assets/readiness-map.webp) Readiness in Org |
| ![The Forge's editor](../../assets/editor.webp) The Forge's editor | ![Learn's home on a phone](phone.webp) On a phone |

## One look

- Guildhall has one theme. The browser can still apply system accessibility settings. Its tokens are the `:root` block at the head of `index.css`, and only that head holds colors. `web/src/look.test.ts` fails on a color or a text size in any other file, and on a pair of tokens with too little contrast.
- It is a night with a neon grid: thin lines with cyan corner marks (`.panel`), the lit window (`.window`) for sign-in, setup and dialogs, and the gradient button with its cut corners (`.btn.primary`).
- **Sites**: Learn blue, Arena pink, Teach green, Org gold, Forge orange, Admin violet, on the tabs only.
- **Text**: 12 at least (a count, a tag, the menu on a phone), 13.5, 14, 15, 16 for lessons, 17 and 30 px, in rem. The root grows to 20 px from 2200 px wide and to 24 px from 3000 px. Chakra Petch for titles, Inter for the rest. The pixel fonts are for section titles, tags on art, XP and the name; never for what must be read at length. JetBrains Mono is for what a person types or copies, and for short values in a column.
- **Art**: pixel art on its own night, made with the `guildhall-art` skill: the hall fills one half of sign-in and setup, a banner heads every Course, Range design and Range Unit, and an avatar stands for a person. Pictures and fonts are files, and a page loads only those it shows.
- Nothing moves by itself but the mark of something at work, and for the first seconds of a page the line to the step a person is at. With reduced motion nothing at all.
- **Parts stand apart** by a line, a tint and the accent of their level, never by a color of their own: a section's title runs out in a thin line, a panel's title is a bar, a heading in a lesson has a mark before it, and tips, code and tables have a tinted head. The icon of a unit says its kind, in one color for each kind.

## Polish

Polish is part of a change, not a later step. A page that works but is hard to read is not done.

- **Desktop first.** A page is laid out for 1440 px and uses the room at 2560. The phone gets its own arrangement of what people do there, not a shrunken desktop.
- **A bar shows how far something is.** One that counts toward done is red below 40%, gold from there and green from 90%. Where more is worse, such as server RAM, it is the other way round. The number stands beside it in words. XP and the steps of a launch say that something moves, and keep their gradient.
- **What happened when is a `TimeChart`**: a bar for each step of time, done green, refused gold, failed red, with its legend and the total over it. Dragging narrows the time, and so do the arrow keys with Shift and Enter. Beside it stand fields for the same two times.
- **Places to fill are blocks** (`Places`), one for each: ready green, on the way gold, and a dashed red edge where there is nobody yet, with a legend once and the numbers beside it. Who is there beyond them is a dot, so that a full team never looks short. Above 24 places they become one bar in the same parts. `Ring` is the same as a sum, `State` the same in a word.
- **Several views of one thing** are a small switch (`Views`) in the header of the page or beside what it changes, so that the page begins with its content. The browser remembers the last one (`keep`).
- **The way through a Work Role is the same everywhere**: `Steps` for its stages side by side, `Training` for what it asks, `HowFar` for one person in a list. Learn and Org take them from `web/src/shared/Standing.tsx`, so a stage has one word and one color.
- **Headings read as levels.** A page title has the bright bar at its left (`PageHeader`), a section the diamond and the line that runs out (`.section-title`), a part the thin bar at its left (`.part`), and the name of a thing in a list none (`.name`). Never a bare heading, and never two levels that look the same.
- **A field looks like a field.** It has a border, a label and an accented focus. Long writing gets Tiptap, not a bare box.
- **Code has the colors of its language**, in a lesson, a review, a report and a command to copy: `Highlight`, with the language from the file's name (`web/src/lib/language.ts`). In a review a changed line shows by its sign, its edge and a tint, and its code keeps its colors. Only a log and what somebody copied stay plain.
- **A state has one color everywhere** (`Badge`): green is done (Passed, Published, Approved), gold needs a look or is under way (In progress, Waiting for review), red went wrong (Failed, Past due), gray is over or not begun (Retired, Not started), blue only tells (You, Linked). The word and often an icon stand with it.
- **A button's color says what it does to a thing**, with its word and icon: green adds or says yes (`add`: Add, New, Invite, Bring back, Approve), gold changes (`edit`: Edit, Change, Rename), red ends, takes away or says no (`danger`: Retire, Remove, Delete, End, Decline). Each has a tinted frame and lights up under the pointer. The gradient stays with the one next step of the page, and `normal` and `plain` with what only opens or goes somewhere. The icon says the same: a plus adds, a pencil changes, a bin takes away. A bin beside many rows is an icon without a frame.
- **Columns line up.** A number stands in the middle under its column's name (`nums` of `Table`, `num` of `Cell`), in one color for the column, and gray when it is 0. Names, text and faces start at the left. A row's buttons stay in one line at the right.
- **A tree shows its branches**: a green corner leads from a row to what it is in.
- **Cards share one grid.** Things to look through stand in one grid of small cards (`SMALL_CARDS`), and filters choose the group. A heading and a line for each group make the page long and leave holes beside a group of one.
- **People have faces.** Where a few people are named, their avatar stands with the name.
- **A drawing where it explains more than words**, with React Flow and arrows that say where a line leads, by the rules in [rich-ui.md](../rich-ui.md).
- **Art where it helps somebody know a place**: a banner, an empty page, an example. New art is made in this style with the `guildhall-art` skill.
- **One part for one thing.** A bar is `Bar`, which finds its color in `web/src/lib/bar.ts`. A button is `Button`. A heading is the `h1` of `PageHeader`, `.section-title`, `.part` or `.name`. A field is `.input`, and a box to tick has its look in `index.css`. `look.test.ts` holds them and their contrast, so a page cannot drift from the others.

## A page

- One job, one `h1` (`PageHeader`), and **one primary button: the next step**. A line under the title is for what the page does not show by itself, such as who teaches a Class; a page whose title says it has none. It follows the state: Launch, then Open in browser, then Submit. What destroys has the danger look, stands last, and asks first (`ConfirmWindow`), naming what is lost.
- **One way back**: the breadcrumb, which `useTrail` fills. No back buttons. Back, or the breadcrumb to the page they came from, brings a person to a list as they left it: its filter, how much of it showed, and the focus on the row they opened (`useKept` in `web/src/shared/place.ts`). From the menu it begins whole. Chips above the title switch only between related pages.
- **A list** reads the soonest or newest first and shows a thing once, with its versions inside. One that can grow long comes in pages from the server (`usePage`), and what is over has a filter of its own. Use `Listing` with a `Table`, or `.rows` with `.way` for things to act on. The row opens the thing; its actions are on the page or in the window it opens. Only a state that differs gets a `Badge`; the usual one is not said, and nothing is said twice.
- **On a phone** a table is a card for each row: the thing first, then a label and a value on each line (`Cell`), without what is empty (`NoCell`). A row's badge and button (`.acts`) go under its text. A table of a lesson with three columns or more is one too (`headings` in `CourseMarkdown.tsx`). Nothing scrolls sideways at 320 px but a code block, whose columns a wrap would break, or a table in a lesson with a word too long for it.
- **Loading, failed and empty** are three states: `Loading`, `ReadError` with its one Retry, `EmptyState`. A failed read never looks empty, and locks what would rest on it. Its message and Retry stay in place while it is read again (`web/src/lib/failures.ts`), so the keyboard keeps its place. An empty part of a page is `small`; art is for a page with nothing at all.
- **What few need is folded**: hashes (`LongId`), raw records, logs, other ways in, and in a row its units (`details`), which open in place. It is read when it is opened.
- Text keeps to 75 characters a line; lists and editors use the room (`wide` on a page of a site's `PAGES`).
- **What gives somebody something** is done at one press and says what came of it (`Outcome` in `web/src/sites/org/change.tsx`). What takes something away from several people, or for good, is looked at first (`Review`). Both name whoever it could not be done for, and why.
- What costs something says so before it runs: VMs, RAM, the network, how long it lives.
- Home has one illustrated next action, up to three other obligations and a link to Portfolio. Keep the first blocked invitation and each urgent Range visible. The calendar and latest earned milestone sit alongside the work on desktop. Keep Results, Current, Schedule and Saved together on one scrollable Portfolio. The header links jump to sections without resetting filters. Show the upcoming dates first and offer the month grid on request. A Campaign opens on the current Course in the timeline or the learner’s saved Path view.
- Course cards distinguish required and optional Range Units. A lesson starts with the outline folded below 1280 px so the reading column has room on a small laptop. An explicit Outline choice takes precedence.
- **Range** opens a nonmodal panel directly above the bottom-right button, even with the outline open. Keep **Minimize** in view and the lesson scrollable. Show progress in place after launch. Keep refusals visible. Minimize on outside click, keyboard focus returning to the lesson, or Escape. Keep status on the button. The Range Unit itself owns instructions, Checks and Submit.
- In Teach, a Class opens on Progress with one Course or Campaign in focus. Compare all shows the full roster grid. Keep enrollment controls under People and scope missed items to the selected Class and Course version.

## Authoring and running a Simulation

Use a compact cover grid for finding a Course and an explicit edit action inside its overview. Use an ordered list with keyboard controls for Paths. Keep Scenario authoring in Forge. Teach Home links directly to active rosters and outstanding cleanup. The Simulation list groups Live, Upcoming and History, each with the picture of its Scenario: a live one is a `Hero`, an upcoming one a card, and history is rows. Courses and Classes are cards with how far people are in sums, and a Class shows the faces of its members. Needs attention crosses all three and includes removals until confirmed. A run link keeps its ID and filter. Load only summaries until someone opens a roster. In Teach, show the roster and resource totals before commitment. The page of a run has its picture, state and next step on top (`Hero`), a card for each participant, and who runs it beside them. A card names the current step under its bar, and has a gold edge (`panel waits`) when somebody has to look. View Range and the next step stand on the card, and what is rarer behind **More**. A window about one person shows their face, and says what happens to their machines, their calendar and their way back. In Learn, open the same personal Simulation page from Home, the calendar, notifications and Portfolio. Keep the briefing visible before release, the task beside a live workstation and a read-only result after End. An Arena challenge keeps the run ID and a return link.

## Windows

A window or drawer is a native `dialog` (`Window`, `FormWindow`, `ConfirmWindow`). The focus stays in it and goes back to what opened it. Escape closes it, but not while it is busy, and a refusal stays in it with what was typed. The action names the outcome: "Destroy", not "OK".

A window to choose or launch something big (`big`) has two halves on a wide screen: what it is and costs, and its map. Its one button stays at the foot.

## The console

The machine has the whole window, and a panel beside it folds away behind an arrow at its edge: what acts on the machine on top (full screen, Ctrl+Alt+Del, reconnect), then the instructions, the Checks to answer, and the machine's login and clipboard, one at a time. What a person did with the panel last holds. Beside the machine there is no menu, as each pixel is its screen.

## Words

The words of the [glossary](../glossary.md), capitalized. "1 Check", "2 VMs". Names in examples are written like names: Night Watch, Red Team. Dates are "26 Dec" and "26 Dec 14:05" in the reader's time, with the year only when it is another one, through `lib/format.ts`; where a closing time counts, it is 2026-12-26 00:00 with the zone; waits are "about 25 min". A unit that counts toward nothing is "Optional", a quiz "Practice". A person is the name before the @, and the whole address in the record of what they answer for: who saved a revision, sent, tested or approved a release. Plain hyphens.

## Access

WCAG AA. A color always comes with a word or an icon. A short button carries the rest of its name in `sr-only` text. Nothing is said by a `title` tooltip alone, as keys and fingers cannot open one: what a choice leads to is written beside it. Only a change that is rare is announced (`role="status"`), never a countdown. `checkAll` in `web/e2e/check.ts` holds contrast, names, focus, keyboard, one `h1`, one primary button and page width at 390 and 1440 px. See [browser test scope](../testing.md#browser-test-scope).

## Adding or changing a page

1. Add it to `PAGES` in its site's `index.tsx`, and to `MENU` if people go there first.
2. Add it to `web/e2e/pages-<role>.e2e.ts`. It may read at most 12 answers when it opens, and none twice. Call `checkAll` for a window it opens.
3. If it is part of one of the usual tasks (join and start a Course, launch and finish a Range Unit, assign, see who is stuck, change and publish), `web/e2e/presses.e2e.ts` prints the presses it takes, to see what a change does to them.
4. Look at it at 390 and 1440 px, and at 2560 px when its layout is new. `GUILDHALL_SHOTS=<folder> scripts/test.sh e2e <file>` keeps the pictures a flow takes.
5. When one of the pictures above is no longer true, take it again. Most of them are those of the README and the tour, so that there is one set to keep true.
