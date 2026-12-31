# Three faults

The office has two servers in one network, and you sit in another:

- `web.guild.test` runs the intranet site on port 8080.
- `files.guild.test` runs the file site on port 8000.

Colleagues report that neither opens. The programs themselves are fine and run on both servers.

## Part 1: work on Kali

Launch the Range and open a terminal on the Kali desktop. Stay on Kali for both files. If you already connected to a server, type `exit` to return to Kali first.

1. Save Kali’s default gateway IP address in `/home/kali/gateway.txt`.
2. Save the IPv4 address that DNS returns for `files.guild.test` in `/home/kali/files.txt`.

Each file should contain just one address, without labels or a complete route. Check the filenames and contents on Kali. You can **Submit** now to check your work before connecting to either server.

## Part 2: repair the servers

Both servers take the same login over SSH, the account `ops` with the password `guildhall`:

```console
$ ssh ops@web.guild.test
$ exit
$ ssh ops@files.guild.test
$ exit
```

`sudo` asks for the same password.

Connect to one server at a time. Run `exit` after each repair and test the site from Kali.

3. **The intranet site** should open from your desktop: `http://web.guild.test:8080/`. Its settings are in `/etc/intranet.conf`, and its service is called `intranet`.
4. **The file site** should open from your desktop: `http://files.guild.test:8000/`. Test it by opening `/prices.txt`.
5. **The file server firewall** must stay on and allow the file site.
6. **The web server** also has to reach the file server by its name, as it copies files from there each night. That fails with the name, on this one machine only.

## Part 3: clean up

7. On `files.guild.test`, one more program listens on a port that nobody wrote down. Find the port, connect to it **on that server**, and type the code it answers with.

> [!TIP]
> For the last one, `nc -w 3 localhost PORT` connects to a port and shows what it says.

Press **Submit** as often as you like. Hints cost no points.
