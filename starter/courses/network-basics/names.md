## The address works, the name does not

People type names, and machines need addresses. **DNS** is the service that turns one into the other. If `ping 10.7.10.10` works and `ping web.guild.test` does not, you have learned a lot: the network is fine, and the name is the fault.

## Ask DNS

```console
$ dig +short web.guild.test
10.7.10.10
```

`dig` asks the DNS server and shows its answer. `+short` leaves out the details. An empty answer means that DNS does not know this name.

Which DNS server does your machine ask? It is written here:

```console
$ cat /etc/resolv.conf
nameserver 10.7.20.254
```

## DNS is not asked first

Each machine also has a small list of its own, `/etc/hosts`. On most machines it is read **before** DNS, and what it says wins:

```console
$ cat /etc/hosts
127.0.0.1    localhost
203.0.113.8  shop.guild.test
```

An old line in this file is a classic fault: a server moved, DNS was corrected, and one single machine still goes to the old address. `dig` does not read this file, so it shows nothing wrong. `getent` looks a name up as programs do, with both sources:

```console
$ dig +short shop.guild.test
10.7.10.30
$ getent hosts shop.guild.test
203.0.113.8     shop.guild.test
```

Two different answers: look into `/etc/hosts`.

| Command | Reads |
| --- | --- |
| `dig +short NAME` | DNS only |
| `getent hosts NAME` | What programs get: `/etc/hosts` first, then DNS |
