## Five questions, from the bottom up

| Question | Type |
| --- | --- |
| Do I have an address? | `ip address` |
| Where is my gateway? | `ip route` |
| Does the machine answer? | `ping -c 3 ADDRESS` |
| What does DNS say? | `dig +short NAME` |
| What do programs get? | `getent hosts NAME` |
| Who listens on this machine? | `sudo ss -tlnp` |
| Can I reach that port? | `nc -nvz -w 3 ADDRESS PORT` |
| Does the website answer? | `curl -m 5 http://NAME:PORT/` |
| What does the firewall allow? | `sudo ufw status` |

## What an answer means

| You see | Look at |
| --- | --- |
| Could not connect, or refused, at once | The program and its listening address |
| Nothing until the time is up | A firewall, or a wrong address |
| Could not resolve host | DNS and `/etc/hosts` |
| Works by address, not by name | DNS and `/etc/hosts` |
| Works on the server, not from outside | `127.0.0.1` as listening address, or the firewall |

## The same on Windows

| Linux | Windows |
| --- | --- |
| `ip address` | `ipconfig /all` |
| `ip route` | `route print` |
| `dig NAME` | `Resolve-DnsName NAME` |
| `ss -tlnp` | `Get-NetTCPConnection -State Listen` |
| `nc -nvz ADDRESS PORT` | `Test-NetConnection NAME -Port PORT` |

## Before you close the ticket

- [ ] Does it work from the machine that had the problem?
- [ ] Did I take back what did not help?
- [ ] Is the firewall still on?
