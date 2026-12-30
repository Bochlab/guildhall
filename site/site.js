const said = document.createElement("p") // tells a screen reader what a press did
said.className = "said"
said.setAttribute("role", "status")
document.body.append(said)
for (const button of document.querySelectorAll(".code button")) {
  const code = button.closest(".code").querySelector("code")
  const label = button.textContent
  let timer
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
    clearTimeout(timer)
    timer = setTimeout(() => { button.textContent = label; said.textContent = "" }, 2000)
  })
}

// Older bookmarks landed on the combined reference.
function followBookmark() {
  const link = document.getElementById(location.hash.slice(1))
  if (link?.matches("nav[hidden] a")) location.replace(link.href)
}
followBookmark()
window.addEventListener("hashchange", followBookmark)

const menu = document.querySelector(".menu")
const outline = document.querySelector(".contents")
const desktop = matchMedia("(min-width: 901px)")
const wide = matchMedia("(min-width: 1161px)")
if (menu) {
  const position = "guildhall:" + menu.querySelector("nav").ariaLabel
  const groups = document.querySelectorAll("[data-group]")
  function restore() {
    for (const group of groups) {
      try { group.open = localStorage.getItem("guildhall:" + group.dataset.group) !== "closed" } catch {}
    }
    menu.open = desktop.matches
    if (outline) outline.open = wide.matches
    if (menu.open) {
      try { menu.scrollTop = Number(sessionStorage.getItem(position)) } catch {}
      const active = menu.querySelector('[aria-current="page"]')
      if (active?.offsetHeight) {
        const rect = active.getBoundingClientRect()
        const rail = menu.getBoundingClientRect()
        if (rect.bottom > rail.bottom) menu.scrollTop += rect.bottom - rail.bottom
        if (rect.top < rail.top) menu.scrollTop -= rail.top - rect.top
      }
    }
  }
  restore()
  window.addEventListener("pageshow", restore)
  desktop.addEventListener("change", restore)
  wide.addEventListener("change", restore)
  for (const group of groups) {
    new MutationObserver(() => {
      try { localStorage.setItem("guildhall:" + group.dataset.group, group.open ? "open" : "closed") } catch {}
    }).observe(group, { attributeFilter: ["open"] })
  }
  window.addEventListener("pagehide", () => {
    if (desktop.matches) {
      try { sessionStorage.setItem(position, menu.scrollTop) } catch {}
    }
  })
  for (const fold of [menu, outline].filter(Boolean)) {
    fold.addEventListener("keydown", e => {
      const summary = fold.querySelector("summary")
      if (e.key === "Escape" && summary.offsetHeight) {
        fold.open = false
        summary.focus()
      }
    })
  }
}

const header = document.querySelector(".top")
if (outline) {
  const links = [...outline.querySelectorAll("a")]
  const headings = links.map(a => document.getElementById(a.hash.slice(1)))
  let current
  function highlight() {
    const bottom = scrollY > 0 && scrollY + innerHeight >= document.documentElement.scrollHeight - 1
    const next = bottom ? links.at(-1) : links[headings.findLastIndex(h => h.getBoundingClientRect().top <= header.offsetHeight + 32)]
    if (next === current) return
    current?.removeAttribute("aria-current")
    current = next
    current?.setAttribute("aria-current", "location")
    if (current && wide.matches) {
      const group = current.closest(".contents details")
      if (group) group.open = true
      const rect = current.getBoundingClientRect()
      const rail = outline.getBoundingClientRect()
      if (rect.bottom > rail.bottom || rect.top < rail.top) outline.scrollTop += rect.top - rail.top
    }
  }
  outline.addEventListener("click", e => {
    const link = e.target.closest("a")
    if (!link || wide.matches) return
    outline.open = false
    document.getElementById(link.hash.slice(1)).querySelector("a").focus({ preventScroll: true })
  })
  window.addEventListener("scroll", highlight, { passive: true })
  window.addEventListener("resize", highlight)
  window.addEventListener("pageshow", highlight)
  new ResizeObserver(highlight).observe(document.body)
  highlight()
}

const site = new URL(".", import.meta.url)
const box = document.querySelector("#search")
const results = box.querySelector(".results")
const field = box.querySelector("input")
const state = box.querySelector("[role=status]")
const list = box.querySelector("ul")
const most = 20
let entries, loading, opener
box.hidden = false

async function show() {
  results.hidden = false
  if (!entries) {
    state.textContent = "Loading…"
    loading ??= fetch(new URL("search.json", site)).then(async response => {
      if (!response.ok) throw Error(response.status)
      return (await response.json()).map(e => [...e, ...[e[0], e[2], e[3]].map(x => x.toLowerCase())])
    })
    try {
      entries = await loading
    } catch {
      loading = undefined
      state.textContent = "Search could not load. Type or press Enter to retry."
      return
    }
  }
  if (!results.hidden) look()
}

function close() {
  results.hidden = true
}

// Allow one insertion, deletion or substitution in a longer search word.
function near(word, candidate) {
  if (word.length < 4 || Math.abs(word.length - candidate.length) > 1) return false
  let i = 0
  while (i < word.length && word[i] === candidate[i]) i++
  return word.slice(i + Number(word.length >= candidate.length)) === candidate.slice(i + Number(word.length <= candidate.length))
}

function rank(words, fuzzy) {
  return entries.map(e => {
    const [, , , , page, heading, body] = e
    let score = heading.startsWith(words.join(" ")) ? 30 : 0
    for (const word of words) {
      if (heading.includes(word)) score += 10
      else if (page.includes(word)) score += 4
      else if (body.includes(word)) score++
      else if (!fuzzy || !(heading + " " + page).split(/\W+/).some(x => near(word, x))) return [e, 0]
    }
    return [e, score || 1]
  }).filter(([, score]) => score).sort((a, b) => b[1] - a[1])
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
  let found = words.length ? rank(words, false) : entries.filter(e => e[1].startsWith("docs/") && !e[2]).map(e => [e])
  if (!found.length) found = rank(words, true)
  state.textContent = !found.length ? "Nothing found. Try fewer or other words."
    : found.length > most ? "The first " + most + " of " + found.length + " results" : found.length + (found.length > 1 ? " results" : " result")
  for (const [[page, address, heading, text]] of found.slice(0, most)) {
    const a = Object.assign(document.createElement("a"), { href: new URL(address, site) })
    a.append(Object.assign(document.createElement("b"), { textContent: heading || page }), Object.assign(document.createElement("small"), { textContent: address.startsWith("docs/") ? "Guide · " + page : page }))
    const p = document.createElement("span")
    if (words.length) p.append(...around(text, words))
    a.append(p)
    const li = document.createElement("li")
    li.append(a)
    list.append(li)
  }
}

field.addEventListener("focus", show)
field.addEventListener("click", () => { if (results.hidden) show() })
field.addEventListener("input", show)
list.addEventListener("click", close)
box.addEventListener("submit", async e => {
  e.preventDefault()
  const query = field.value
  if (!query.trim()) return
  await show()
  if (!results.hidden && field.value === query) list.querySelector("a")?.click()
})
for (const event of ["focusin", "pointerdown"]) document.addEventListener(event, e => {
  if (!box.contains(e.target)) close()
})
box.addEventListener("keydown", e => {
  if (e.key === "Escape") {
    e.preventDefault()
    close()
    if (opener) opener.focus()
    else field.blur()
    opener = null
  }
  if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return
  e.preventDefault()
  const stops = [field, ...list.querySelectorAll("a")]
  stops[(stops.indexOf(document.activeElement) + (e.key === "ArrowDown" ? 1 : -1) + stops.length) % stops.length].focus()
})
document.addEventListener("keydown", e => {
  if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || e.target.closest("input,textarea,select,[contenteditable]")) return
  e.preventDefault()
  opener = document.activeElement === document.body ? null : document.activeElement
  field.focus()
  field.select()
})

// Keep the original file links for modified clicks and browsers without dialogs.
const viewer = document.createElement("dialog")
if (viewer.showModal && document.querySelector('main a[href$=".webp"] img')) {
  viewer.className = "viewer"
  viewer.setAttribute("aria-label", "Screenshot")
  viewer.innerHTML = `<div><button class="zoom btn">Zoom in</button><button class="dismiss btn" autofocus>Close</button></div>
    <div class="stage"><img alt=""></div>`
  document.body.append(viewer)
  const picture = viewer.querySelector("img")
  const zoom = viewer.querySelector(".zoom")
  const stage = viewer.querySelector(".stage")
  let source
  for (const link of document.querySelectorAll('main a[href$=".webp"]')) {
    const image = link.querySelector("img")
    if (!image) continue
    link.setAttribute("aria-haspopup", "dialog")
    link.addEventListener("click", e => {
      if (e.button || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return
      e.preventDefault()
      source = link
      picture.src = link.getAttribute("href")
      picture.alt = image.alt
      viewer.showModal()
    })
  }
  function fit(large) {
    viewer.classList.toggle("large", large)
    zoom.textContent = large ? "Fit to screen" : "Zoom in"
    stage.scrollTo(0, 0)
  }
  zoom.onclick = picture.onclick = () => fit(!viewer.classList.contains("large"))
  viewer.querySelector(".dismiss").onclick = () => viewer.close()
  viewer.onclick = e => { if (e.target === viewer || e.target === stage) viewer.close() }
  viewer.onclose = () => {
    fit(false)
    picture.removeAttribute("src")
    source.focus({ preventScroll: true })
  }
}
