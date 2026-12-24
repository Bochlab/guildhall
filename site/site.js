// Copy buttons and the search, which are of no use without this script and so hidden until it runs. The menu in older browsers
// is below them. Everything else is HTML and CSS.
const said = document.createElement("p") // tells a screen reader what a press did
said.className = "said"
said.setAttribute("role", "status")
document.body.append(said)
for (const button of document.querySelectorAll(".code button")) {
  const code = button.closest(".code").querySelector("code")
  button.hidden = false
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(code.textContent)
      button.textContent = "Copied"
    } catch { // no clipboard over plain http: select it, so that the person's own copy takes it
      getSelection().selectAllChildren(code)
      button.textContent = "Selected"
    }
    said.textContent = button.textContent
    setTimeout(() => { button.textContent = "Copy"; said.textContent = "" }, 2000)
  })
}

// Beside the text the menu and the contents are open. A browser that does not know ::details-content has to open them.
if (!CSS.supports("selector(::details-content)")) {
  for (const [folded, width] of [[".menu", "60rem"], [".contents, .contents details", "80rem"]]) {
    if (matchMedia("(min-width: " + width + ")").matches) for (const d of document.querySelectorAll(folded)) d.open = true
  }
}

// The search. What it looks through is one file of the site, search.json, read when the search is first opened.
const site = new URL(".", import.meta.url)
const find = document.querySelector(".find")
const box = document.querySelector("#search")
const field = box.querySelector("input")
const state = box.querySelector("[role=status]")
const list = box.querySelector("ul")
const most = 20
let entries // each [page, address, heading, text], and the first, third and fourth in small letters
find.hidden = false

async function open() {
  if (!box.open) box.showModal()
  field.select()
  if (entries) return
  try {
    const answer = await fetch(new URL("search.json", site))
    if (!answer.ok) throw new Error(answer.status)
    entries = (await answer.json()).map((e) => [...e, ...[e[0], e[2], e[3]].map((x) => x.toLowerCase())])
    look()
  } catch {
    state.textContent = "The search did not load. Close this and try again."
  }
}

/** The text around the first word found in it, with the words marked. */
function around(text, words) {
  const low = text.toLowerCase()
  const at = Math.min(...words.map((w) => low.indexOf(w)).filter((i) => i >= 0))
  const from = at > 50 && at < Infinity ? low.lastIndexOf(" ", at - 40) + 1 : 0
  const cut = (from ? "... " : "") + (text.length > from + 160 ? text.slice(from, from + 160).replace(/ \S*$/, " ...") : text.slice(from))
  const any = new RegExp("(" + words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|") + ")", "i")
  return cut.split(any).map((x, i) => i % 2 ? Object.assign(document.createElement("mark"), { textContent: x }) : x)
}

function look() {
  const words = field.value.toLowerCase().split(/\s+/).filter(Boolean)
  list.replaceChildren()
  state.textContent = ""
  if (!entries || !words.length) return
  // Every word is somewhere in it. One in the heading counts most, then one in the page's name.
  const found = entries.map((e) => [e, words.reduce((sum, w) => sum && (e[5].includes(w) ? sum + 9 : e[4].includes(w) ? sum + 3 : e[6].includes(w) ? sum + 1 : 0), 1)])
    .filter(([, score]) => score).sort((a, b) => b[1] - a[1])
  state.textContent = !found.length ? "Nothing found. Try fewer or other words."
    : found.length > most ? "The first " + most + " of " + found.length + " results" : found.length + (found.length > 1 ? " results" : " result")
  for (const [[page, address, heading, text]] of found.slice(0, most)) {
    const a = Object.assign(document.createElement("a"), { href: new URL(address, site) })
    a.append(Object.assign(document.createElement("b"), { textContent: heading || page }), Object.assign(document.createElement("small"), { textContent: heading ? page : "" }))
    const p = document.createElement("span")
    p.append(...around(text, words))
    a.append(p)
    const li = document.createElement("li")
    li.append(a)
    list.append(li)
  }
}

find.addEventListener("click", open)
field.addEventListener("input", look)
box.querySelector("button").addEventListener("click", () => box.close())
list.addEventListener("click", (e) => { if (e.target.closest("a")) box.close() }) // the heading may be on this page
box.querySelector("form").addEventListener("submit", (e) => { e.preventDefault(); list.querySelector("a")?.click() })
box.addEventListener("keydown", (e) => {
  if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return
  const stops = [field, ...list.querySelectorAll("a")]
  const to = stops[stops.indexOf(document.activeElement) + (e.key === "ArrowDown" ? 1 : -1)]
  if (to) { e.preventDefault(); to.focus() }
})
document.addEventListener("keydown", (e) => {
  if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || box.open || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return
  e.preventDefault()
  open()
})
