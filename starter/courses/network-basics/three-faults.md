# Three faults

The office has two servers in one network, and you sit in another:

- `web.guild.test` runs the intranet site on port 8080.
- `files.guild.test` runs the file site on port 8000.

Colleagues report that neither opens. The programs themselves are fine and run on both servers.

## Get in

Launch the Range and open the Kali desktop. Both servers take the same login over SSH, the account `ops` with the password `guildhall`:

```console
$ ssh ops@web.guild.test
$ exit
$ ssh ops@files.guild.test
```

`sudo` asks for the same password.

## Part 1: know your own network

On the Kali desktop, write down two facts, each in a file of its own that holds only the address:

1. The address of your **gateway**, in `/home/kali/gateway.txt`.
2. The address that DNS gives for `files.guild.test`, in `/home/kali/files.txt`.

## Part 2: repair

3. **The intranet site** should open from your desktop: `http://web.guild.test:8080/`. Its settings are in `/etc/intranet.conf`, and its service is called `intranet`.
4. **The file site** should open from your desktop: `http://files.guild.test:8000/`. The firewall of that server stays on.
5. **The web server** also has to reach the file server by its name, as it copies files from there each night. That fails with the name, on this one machine only.

## Part 3: clean up

6. On `files.guild.test`, one more program listens on a port that nobody wrote down. Find the port, connect to it **on that server**, and type the code it answers with.

> [!TIP]
> For the last one, `nc -w 3 localhost PORT` connects to a port and shows what it says.

Press **Submit** as often as you like. Hints cost no points.
