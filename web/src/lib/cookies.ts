const PROBE = "__Host-Http-guildhall_probe"

/**
 * Whether this browser lets no script set a __Host-Http- cookie, found by trying. Guildhall's login has that prefix, and a
 * publisher's package on the same host name shares its cookies: in a browser without the rule, the package's script
 * could plant a login of its choosing. The try is honest because it runs on Guildhall's own page before any package did.
 */
export function cookiesApart(doc: { cookie: string } = document): boolean {
  doc.cookie = `${PROBE}=1; Path=/; Secure`
  const planted = doc.cookie.split("; ").some((c) => c.startsWith(`${PROBE}=`))
  if (planted) doc.cookie = `${PROBE}=; Path=/; Secure; Max-Age=0`
  return !planted
}
