## Ten windows, one connection

Each `ssh` makes a connection of its own: it signs in again, and through a gateway it takes a second or two. SSH can share one connection instead. The first session is the **master**. It opens a **control socket**, a special file on your machine, and later sessions go through it. They are often called the **slaves** of that master. They start at once and ask for no password.

```diagram
alt: The first session holds the connection. The others reach it through the control socket.
First ssh (master) -> Server: one connection
Second ssh -> Control socket
scp -> Control socket
Control socket -> First ssh (master)
```

## Try it by hand

```console
$ ssh -M -S ~/.ssh/shop.sock -fN ana@shop.guild.test
$ ssh -S ~/.ssh/shop.sock ana@shop.guild.test uptime
 09:14:02 up 12 days,  1:03,  0 users,  load average: 0.00, 0.01, 0.00
```

| Option | Means |
| --- | --- |
| `-M` | Be the master |
| `-S FILE` | The control socket to make or to use |
| `-f` | Go to the background once signed in |
| `-N` | Run no command: only hold the connection |

## Let the settings do it

In `~/.ssh/config`, it works for every `ssh shop` without a word more:

```text
Host shop
    HostName shop.guild.test
    User ana
    ControlMaster auto
    ControlPath ~/.ssh/%r@%h-%p
    ControlPersist 10m
```

- `ControlMaster auto`: use a master if there is one, or else become it.
- `ControlPath`: where the socket lies. `%r`, `%h` and `%p` stand for the account, the server and the port, so that each server has its own.
- `ControlPersist 10m`: the master stays for ten minutes after its last session ended.

## Talk to the master

```console
$ ssh -O check shop
Master running (pid=4711)
$ ssh -O exit shop
Exit request sent.
```

`-O check` asks whether one runs, `-O stop` lets it take no new sessions, and `-O exit` ends it with all its sessions. You need the last one after you were added to a group on the server, as a shared session still has your old groups.

> [!WARNING]
> Whoever can use the socket can use your connection without a key or a password. Keep it in `~/.ssh`, which only you may open, and never in a shared folder such as `/tmp`.
