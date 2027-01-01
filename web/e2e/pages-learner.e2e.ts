import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("a learner's pages", () => everyPage("learner", [
  "/",
  "/learning",
  "/learning/saved",
  "/learning/results",
  "/learning/agenda",
  "/simulations",
  "/courses",
  "/courses/linux-first-steps",
  "/courses/linux-first-steps/:unit",
  "/arena",
  "/arena/first-flag",
  "/arena/first-flag/flag",
  "/qualifications",
  "/qualifications/:role",
  "/ranges",
  "/profile",
  "/teach",
  "/org",
  "/org/qualifications",
  "/org/qualifications/:role",
  "/org/qualifications/:role/skillbook",
  "/org/readiness",
  "/forge",
  "/admin",
]))
