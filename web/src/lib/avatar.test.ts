import { expect, test } from "vitest"
import { avatarOf } from "@/components/ui"

// The same pairs are in internal/catalog/scoreboard_test.go: a Scoreboard picks by the address on the server.
test("a person without a pick has the picture their address gives them", () => {
  expect(["ana@example.com", "ben@example.com", "zoë.𝒜@example.com", "a-much-longer-address@training.example.com"].map((e) => avatarOf(e)))
    .toEqual(["werewolf", "vampire", "brawler", "robot"])
  expect(avatarOf("ana@example.com", "pirate")).toBe("pirate")
})
