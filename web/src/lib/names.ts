import type { Named } from "@/api/types"

let names = new Map<string, string>()

/** Takes the names people gave themselves, as the server lets this person read them (GET /api/names). Two people of one name
 * are told apart by the part of their email before the @, or by the whole of it. */
export function setNames(list: Named[]) {
  const local = (email: string) => email.split("@")[0]
  const same = (a: Named, b: Named) => a.name.toLowerCase() === b.name.toLowerCase()
  names = new Map(list.filter((x) => x.name).map((x) => {
    const others = list.filter((y) => y.email !== x.email && same(x, y))
    return [x.email, !others.length ? x.name : `${x.name} (${others.some((y) => local(y.email) === local(x.email)) ? x.email : local(x.email)})`]
  }))
}

/** What a person goes by here: the name they gave themselves, else their email before the @. */
export const nameOf = (email: string) => names.get(email) ?? email.split("@")[0]
