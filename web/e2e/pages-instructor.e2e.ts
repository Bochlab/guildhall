import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Instructor's pages", () => everyPage("instructor", {
  "/teach": 6,
  "/teach/classes": 7,
  "/teach/classes/everyone": 7,
  "/teach/classes/:class": 6,
  "/teach/classes/:class/ranges/:range": 8,
  "/teach/assignments": 6,
  "/teach/assignments/new": 10,
  "/teach/assignments/:assignment": 7,
  "/teach/assignments/:assignment/ranges/:range": 8,
  "/teach/courses": 7,
  "/teach/courses/linux-first-steps": 10,
  "/teach/courses/linux-first-steps/people": 10,
  "/teach/courses/linux-first-steps/people/:person": 10,
  "/teach/designs": 6,
  "/teach/designs/kali-desktop": 6,
  "/teach/reviews": 7,
  "/teach/reviews/:exam/:person": 7,
  "/forge": 2,
}))
