import { expect, test } from "vitest"
import { timeLeft } from "./countdown"

test("hours and minutes, then minutes and seconds in the last hour", () => {
  expect(timeLeft(((23 * 60 + 59) * 60 + 59) * 1000)).toBe("23h 59m")
  expect(timeLeft(3600 * 1000)).toBe("1h 0m")
  expect(timeLeft(3599 * 1000)).toBe("59m 59s")
  expect(timeLeft(0)).toBe("ending now")
  expect(timeLeft(-5000)).toBe("ending now")
})
