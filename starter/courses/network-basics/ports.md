## One machine, many services

An address leads to a machine. A **port**, a number from 1 to 65535, leads to one program on it. A program that waits for visitors **listens** on a port.

| Port | Usually |
| --- | --- |
| 22 | SSH |
| 53 | DNS |
| 80 | Websites |
| 443 | Websites, encrypted |
| 3389 | Windows remote desktop |

## Who listens here?

On the server itself, `ss` shows it. You may know its older sister `netstat`, which takes the same letters:

```console
$ sudo ss -tlnp
State   Local Address:Port  Peer Address:Port  Process
LISTEN  0.0.0.0:22          0.0.0.0:*          users:(("sshd",pid=512,fd=3))
LISTEN  127.0.0.1:5432      0.0.0.0:*          users:(("postgres",pid=733,fd=5))
```

| Letter | Means |
| --- | --- |
| `t` | TCP, which most services use. `u` is UDP |
| `l` | Only programs that listen. Leave it out to see open connections |
| `n` | Numbers instead of names |
| `p` | The program. It needs `sudo` |

Read the **local address** with care, as it says who may knock:

- `0.0.0.0:22` or `*:22`: every address of this machine. Others can reach it.
- `127.0.0.1:5432`: this machine only. For everybody else, there is nothing here.

The second is good for a database that only a local program uses. It is a fault for a website.

## Knock from the outside

`curl` asks a website, and `nc` tries any port:

```console
$ curl -m 5 http://web.guild.test/
$ nc -nvz -w 3 10.7.10.10 22
(UNKNOWN) [10.7.10.10] 22 (ssh) open
```

`nc` wants the address here, as `-n` leaves names out. The word `UNKNOWN` only says that it did not look for a name. `-m 5` and `-w 3` give up after that many seconds. What happens tells you where to look:

| You see | It means | Look at |
| --- | --- | --- |
| An answer | It works | The next question |
| `Could not connect` or `Connection refused`, at once | The machine is there, and nobody listens at this address and port | The program and its listening address |
| Nothing until the time is up | Somebody throws your packets away, or the address is wrong | A firewall, then the address |
| `Could not resolve host` | The name has no address | DNS and `/etc/hosts` |

## The firewall of the machine

Many Debian and Ubuntu servers use `ufw`. What no rule allows is thrown away without an answer:

```console
$ sudo ufw status
Status: active
To                         Action      From
22/tcp                     ALLOW       Anywhere
$ sudo ufw allow 443/tcp
Rule added
```

Open the one port you need, never all of them. And do not switch the firewall off to "test" something: it is easy to forget.
