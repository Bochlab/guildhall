// Draws the way where there is room for it. A phone reads the list and loads nothing more.
const room = matchMedia("(min-width: 48rem)")
const box = document.querySelector("#drawing")
let end
async function start() {
  if (!room.matches) return end?.(), end = undefined
  const { draw } = await import("./drawing.js")
  if (room.matches) end ??= draw(box)
}
room.addEventListener("change", start)
start()
