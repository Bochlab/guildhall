import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { invitedLearner, onAdminPage, openPerson, page, shots } from "./staff"

// Someone forgot their password: what the sign-in page says, the link an Admin makes, and the page it opens.

onAdminPage(invitedLearner)

const learner = "learner@example.com", old = "learner horse battery", fresh = "a brand new password"

/** Signs in on the page, and returns it. */
async function signIn(p: Page, password: string) {
  await p.goto("/login")
  await p.getByLabel("Email").fill(learner)
  await p.getByLabel("Password").fill(password)
  await p.getByRole("button", { name: "Sign in", exact: true }).click()
  return p
}

async function inEachTheme(p: Page, name: string) {
  const own = await p.evaluate(() => document.documentElement.dataset.theme!)
  for (const theme of ["guildhall", "light", "dark"]) {
    await p.evaluate((t) => { document.documentElement.dataset.theme = t }, theme)
    await shots(p, `${name}-${theme}`)
  }
  await p.evaluate((t) => { document.documentElement.dataset.theme = t }, own)
}

test("a forgotten password is set anew with a link from an Admin", async ({ browser }) => {
  test.setTimeout(180_000)
  const newPage = async () => (await browser.newContext()).newPage()
  const laptop = await newPage(), phone = await newPage()
  await laptop.goto("/login")
  await expect(laptop.getByText("Ask an Admin for a reset link")).toBeVisible()
  await inEachTheme(laptop, "login")
  await checkAll(laptop, "sign-in page")
  for (const p of [laptop, phone]) await expect(await signIn(p, old)).toHaveURL(/:\d+\/$/)

  const win = await openPerson(page, learner)
  await win.getByRole("button", { name: `Make reset link for ${learner}` }).click()
  const link = win.getByLabel(`Reset link for ${learner}`)
  await expect(link).toBeVisible()
  await checkAll(page, "reset link")
  await inEachTheme(page, "reset-link")
  const url = await link.inputValue()

  // Also where a login of theirs still works, as someone notices when asked for the current password.
  await laptop.goto(url)
  await expect(laptop.getByRole("heading", { level: 1, name: "Set a new password" })).toBeVisible()
  await checkAll(laptop, "reset page")
  await inEachTheme(laptop, "reset-page")
  await laptop.getByLabel("Password", { exact: true }).fill(fresh)
  await laptop.getByRole("button", { name: "Set password" }).click()
  await expect(laptop).toHaveURL(/:\d+\/$/)
  expect(((await (await laptop.request.get("/api/me")).json()) as { email: string }).email).toBe(learner)

  // The login on the other device has ended, and only the new password makes another.
  await phone.reload()
  await expect(phone).toHaveURL(/\/login/)
  await expect((await signIn(phone, old)).getByRole("alert")).toContainText("wrong email or password")
  await expect(await signIn(phone, fresh)).toHaveURL(/:\d+\/$/)

  const stranger = await newPage()
  await stranger.goto(url)
  await stranger.getByLabel("Password", { exact: true }).fill("another new password")
  await stranger.getByRole("button", { name: "Set password" }).click()
  await expect(stranger.getByRole("alert")).toContainText("it was used, replaced, or expired")
  for (const p of [laptop, phone, stranger]) await p.context().close()
})
