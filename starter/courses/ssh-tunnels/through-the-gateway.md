# Through the gateway

You look after `inner.guild.test`. It stands in a network of its own, and only `gate.guild.test` can reach it. Set up your desktop so that this is no trouble any more.

Launch the Range, open the Kali desktop and start a terminal. Both servers take the account `ops` with the password `guildhall`. Do all of this **on the Kali desktop, as the user `kali`**, without `sudo`.

## Part 1: get in with a key

1. Make a key pair, and put your public key onto **both** servers, for the account `ops`.
2. In `~/.ssh/config`, make two short names: `gate` for `gate.guild.test`, and `inner` for `inner.guild.test`, which goes through `gate`. After that, `ssh inner` brings you there in one step.
3. On the inner server, the previous administrator left a code in the file `handover/code.txt` in the home folder of `ops`. Type it as your answer.

## Part 2: share the connection

4. Set up `gate` in the same file so that sessions share one connection. It has to stay open for at least 30 minutes after the last session.

## Part 3: three tunnels

Open these and **leave them open while you press Submit**:

5. **Local.** The inner server has a status page on its own `127.0.0.1`, port 8080. Bring it to port **8080** of your desktop, so that `http://127.0.0.1:8080/` shows it.
6. **Remote.** Make a folder with a file `hello.txt` that holds the word `hello`, and serve it from your desktop with the command below. Then make it reachable on the gateway, at port **9000** of its own `127.0.0.1`.
7. **Dynamic.** Open a SOCKS proxy on port **1080** of your desktop that goes through `gate`. The team wiki, `http://inner.guild.test/`, should open through it.

To serve a folder on port 8000 of your desktop:

```console
$ mkdir -p ~/share && echo hello > ~/share/hello.txt
$ python3 -m http.server --bind 127.0.0.1 --directory ~/share 8000
```

This goes on running, so open a second terminal for the rest.

> [!TIP]
> Test each step before you go on. For the remote one: `ssh gate curl -s http://127.0.0.1:9000/hello.txt`

Press **Submit** as often as you like. Hints cost no points.
