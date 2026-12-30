import { expect, test } from "vitest"
import { estimate, localStart } from "./schedule"

test("a missing VM cost is unknown and the estimate accounts for existing reservations", () => {
  expect(estimate(2, 2, 0, 24, 14).ram).toBeUndefined()
  expect(estimate(2, 0, 6, 24, 14).vms).toBeUndefined()
  expect(estimate(2, 2, 6, 24, 14)).toMatchObject({ vms: 4, ram: 12, short: 2 })
  expect(estimate(2, 2, 6, 24, 12).short).toBe(0)
  expect(estimate(2, 2, 6, 0, 12).short).toBeUndefined()
})

test("a local start must round trip to the minute the instructor chose", () => {
  expect(localStart("")).toBeUndefined()
  expect(localStart("2028-02-30T12:00")).toBeUndefined()
  expect(localStart("2028-02-29T12:00")).toBe(new Date(2028, 1, 29, 12).toISOString())
})
