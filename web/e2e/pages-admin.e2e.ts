import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Admin's pages", () => everyPage("admin", {
  "/": 6,
  "/teach": 6,
  "/teach/courses/linux-first-steps": 11,
  "/teach/designs/kali-desktop": 6,
  "/forge/projects/:project": 7,
  "/admin": 7,
  "/admin/people": 7,
  "/admin/people?person=:person": 8,
  "/admin/ludus": 6,
  "/admin/ludus/ranges": 9, // with the Instructor's failed Range open on it
  "/admin/ludus/content": 6,
  "/admin/settings": 7,
  "/admin/settings/forge": 6,
  "/admin/settings/records": 7,
  "/admin/settings/lms": 6,
  "/admin/audit": 7,
  "/admin/audit/exports": 8,
  "/admin/health": 6,
}))
