## A server that nobody can reach directly

Important servers often stand in a network of their own. The only way in is a **gateway**: you sign in there, and from there you go on. That is safe, and a nuisance: two sign-ins for each window, and the web page of the inner server does not open in your browser at all.

SSH solves all of it. In this Course you learn to sign in with a key, to go through a gateway with one command, to share one connection between many windows, and to carry other programs through SSH in three ways.

```diagram
alt: The desktop reaches the gateway only. The gateway reaches the inner server.
Kali desktop -> gate.guild.test: SSH
gate.guild.test -> inner.guild.test: SSH and web
```

## Start your Range now

It takes about five minutes to build, so begin with it and read on meanwhile:

1. Open [Through the gateway](#through-the-gateway), a later unit of this Course.
2. Press **Launch**.
3. **Read on** brings you back here.

Once it runs, open the Kali desktop, start a terminal and try each command of the lessons as you read. Both servers take the account `ops` with the password `guildhall`.

You should know how to move around in a Linux terminal and what a port is. **Linux basics for administrators** and **Network basics** teach that.
