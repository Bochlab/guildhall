## The page opens on the server, but not in your browser

A database, a status page or a printer's settings often listen only inside a network, or on the server's own `127.0.0.1`. You need it for a minute, and nobody should open a firewall for that. SSH can carry other connections inside its own. That is a **tunnel**, or **port forwarding**, and there are three kinds.

| Option | The port opens on | It leads to |
| --- | --- | --- |
| `-L`, local | your machine | something the server can reach |
| `-R`, remote | the server | something your machine can reach |
| `-D`, dynamic | your machine | anything the server can reach |

In all three, add `-N` to run no command, and `-f` to send SSH to the background.

## Local: fetch a port to you

```console
$ ssh -fN -L 5000:127.0.0.1:3000 shop
$ curl http://127.0.0.1:5000/
```

Read `5000:127.0.0.1:3000` from the left: port 5000 on my machine leads to port 3000 of `127.0.0.1`, **as seen from the server**. So this is the server's own port 3000.

```diagram
alt: A visit to port 5000 on your machine comes out on the server, which passes it on to its own port 3000.
Browser -> Port 5000 here
Port 5000 here -> shop: inside SSH
shop -> 127.0.0.1 port 3000: from the server
```

The middle can also be another machine that only the server reaches: `-L 5000:stock.guild.test:80 shop`.

## Remote: bring a port of yours to the server

You wrote a page on your own machine and want a colleague on the server to see it. The server cannot reach you, but you can reach the server:

```console
$ ssh -fN -R 7000:127.0.0.1:3000 shop
```

Now port 7000 **on the server** leads to port 3000 of your machine. This is also called a reverse tunnel. By default it listens on the server's `127.0.0.1` only, so only people on that server can use it. The setting `GatewayPorts` of the server can change that. Leave it off unless you have a reason.

## Dynamic: one port for everything

With `-L`, you name each target. With `-D`, the program that uses the tunnel says each time where it wants to go. This is called a **SOCKS proxy**, and browsers can use one:

```console
$ ssh -fN -D 1080 shop
$ curl --socks5-hostname 127.0.0.1:1080 http://stock.guild.test/
```

The `hostname` in the option also sends the name through the tunnel, so that the far side looks it up. In Firefox, it is under **Settings > Network Settings > Manual proxy configuration**: SOCKS host `127.0.0.1`, port `1080`, and tick the box that sends DNS through the proxy.

## See your tunnels and close them

```console
$ ss -tln | grep 5000
$ pgrep -af 'ssh -fN'
4802 ssh -fN -L 5000:127.0.0.1:3000 shop
$ kill 4802
```

With a master, you can add a tunnel to it and take it away again, without a new connection:

```console
$ ssh -O forward -L 5000:127.0.0.1:3000 shop
$ ssh -O cancel -L 5000:127.0.0.1:3000 shop
```

> [!IMPORTANT]
> When a master runs, `ssh -fN -L ... shop` hands its tunnel to that master and ends. `pgrep` then finds nothing, and the tunnel stays until you cancel it or the master ends.

> [!CAUTION]
> A tunnel goes around a firewall. At work, open one only where you are allowed to, close it when you are done, and never leave a remote one open for others.
