import { expect, it } from "vitest"
import { movedText } from "./MoveRelease"

it("says who moved to a newer release and who stayed", () => {
  expect(movedText({ moved: 0, kept: 0 }, 3)).toBe("Whoever starts from now on gets release 3.")
  expect(movedText({ moved: 1, kept: 2 }, 3)).toBe("Whoever starts from now on gets release 3. 1 person who had started moves to it, and their progress starts again. 2 people stay on the release they passed or sit an Exam on.")
})
