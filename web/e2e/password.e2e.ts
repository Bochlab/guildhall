import { expect, type Page } from "@playwright/test"
import { checkAll } from "./check"
import { test } from "./server"
import { invitedLearner, onAdminPage, openPerson, page, person, shots } from "./staff"

// Someone forgot their password: what the sign-in page says, the link an Admin makes, and the page it opens. And someone
// who knows theirs changes it.

onAdminPage(invitedLearner)

const learner = "learner@example.com", old = "learner horse battery", fresh = "a brand new password"

/** Signs in on the page, and returns it. */
async function signIn(p: Page, password: string, email = learner) {
  await p.goto("/login")
  await p.getByLabel("Email").fill(email)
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

test("changing one's own password asks for the current one, and ends the other logins but not this one", async ({ browser }) => {
  const email = "changer@example.com"
  const laptop = await person(email, {})
  const phone = await (await browser.newContext()).newPage()
  await expect(await signIn(phone, old, email)).toHaveURL(/:\d+\/$/)

  await laptop.goto("/profile")
  const access = laptop.getByRole("region", { name: "Access" })
  await expect(access).toContainText("Changing it signs you out everywhere else.")
  const change = access.getByRole("button", { name: "Change password" })
  await change.click()
  await checkAll(laptop, "the form that changes a password")

  // A wrong current password changes nothing: the other login goes on.
  await access.getByLabel("Current password").fill("not my password")
  await access.getByLabel("New password").fill(fresh)
  await change.click()
  await expect(access.getByRole("alert")).toContainText("the current password is wrong")
  await phone.goto("/profile")
  await expect(phone.getByRole("heading", { level: 1, name: "changer" })).toBeVisible()

  await access.getByLabel("Current password").fill(old)
  await change.click()
  await expect(access.getByRole("status")).toHaveText("Password changed.")
  await expect(access.getByLabel("Current password")).toHaveCount(0)
  await laptop.reload()
  await expect(laptop.getByRole("heading", { level: 1, name: "changer" })).toBeVisible()

  await phone.reload()
  await expect(phone).toHaveURL(/\/login/)
  await expect((await signIn(phone, old, email)).getByRole("alert")).toContainText("wrong email or password")
  await expect(await signIn(phone, fresh, email)).toHaveURL(/:\d+\/$/)
  for (const p of [laptop, phone]) await p.context().close()
})
