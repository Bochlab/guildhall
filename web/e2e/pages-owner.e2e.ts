import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Owner's pages", () => everyPage("owner", [
  "/org",
  "/org/manage",
  "/org/roles",
  "/org/roles/:role",
  "/org/people",
  "/org/people?org=:org&invite=1",
  "/profile",
  "/teach",
]))
