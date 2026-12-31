import { isoDay } from "@/lib/format"

export function estimate(seats: number, vms: number, ram: number, budget?: number, used?: number) {
  const total = ram > 0 ? seats * ram : undefined
  return {
    vms: vms > 0 ? seats * vms : undefined,
    ram: total,
    short: budget && used !== undefined && total !== undefined ? Math.max(0, total + used - budget) : undefined,
  }
}

export function localMinute(date: Date) {
  return isoDay(date) + "T" + date.toLocaleTimeString("sv-SE").slice(0, 5)
}

// A spring clock change can silently move a nonexistent local time forward.
export function localStart(value: string) {
  const date = new Date(value)
  return Number.isFinite(date.getTime()) && localMinute(date) === value ? date.toISOString() : undefined
}
