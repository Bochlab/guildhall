# Packages of other publishers

A cmi5 package from another publisher is a `cmi5.zip` in a Course of the Forge. It brings pages and scripts of its own. So it plays from an address of its own, the publisher site, and a browser keeps its scripts from Guildhall's pages, answers and logins.

**Approve only packages you trust.** They share the publisher site, so one can read and change what another keeps in the browser, and act in another's open session for the same person. One can also send what a person types into it to its maker.

## Where they play

By default the publisher site is **port 8444 of `GUILDHALL_URL`'s address**, with the same certificate. Let people reach that port, through a firewall too. [Your proxy](proxy.md) serves it as well.

A name on another domain is better, when you have one: it keeps packages furthest from Guildhall, and every browser opens them ([below](#what-a-host-name-of-its-own-changes)). Set it in Guildhall's settings:

```bash
GUILDHALL_DELIVERY_URL=https://content.example.net
```

It still arrives on port 8444 of Guildhall, over HTTPS when Guildhall serves its own, and the certificate must then cover this name too. It may be any address but Guildhall's own, and `https://` when `GUILDHALL_URL` is. Nothing but packages answers on that name.

## What a host name of its own changes

- **Browsers.** On Guildhall's own host name a package opens only in Chrome or Edge 140, Firefox 143, or later. Every other browser, Safari and so all browsers of an iPhone or iPad among them, lets a package's script replace the person's login, so Guildhall opens no package there and says why. On another host name, a subdomain too, any browser opens them.
- **Signing people out.** On Guildhall's own host name a package can fill the browser's cookies, which signs the person out, though never in as someone else. A name on another domain (`content.example.net` for `guildhall.example.com`) closes that.

Courses written in Guildhall need none of this and play in every browser.

The Admin pages Ludus and Health show the site as **Publisher hosting**, with the reason when it is blocked.
