import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("a learner's pages", () => everyPage("learner", {
  "/": 5,
  "/courses": 5,
  "/courses/linux-first-steps": 5,
  "/courses/linux-first-steps/:unit": 5,
  "/arena": 5,
  "/arena/first-flag": 5,
  "/arena/first-flag/flag": 5,
  "/ranges": 5,
  "/profile": 4,
  "/teach": 2,
  "/forge": 2,
  "/admin": 2,
}))
