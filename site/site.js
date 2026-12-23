// Copy buttons, which are of no use without this script and so hidden until it runs. The menu in older browsers is below
// them. Everything else is HTML and CSS.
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
