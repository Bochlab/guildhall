import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Owner's pages", () => everyPage("owner", [
  "/org",
  "/org/manage",
  "/org/teams",
  "/org/qualifications",
  "/org/qualifications/:role",
  "/org/qualifications/:role/skillbook",
  "/org/qualifications/:role/people/:person",
  "/org/readiness",
  "/qualifications/:role",
  "/org/people",
  "/org/people/:person",
  "/org/people?org=:org&add=1",
  "/org/teams/:org",
  "/profile",
  "/teach",
]))
