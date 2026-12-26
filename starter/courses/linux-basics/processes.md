## You stop a program, and two seconds later it is back

A program that runs is a **process**. Each has a number, its PID. Many processes on a server are started and watched by a manager called **systemd**. What it watches is a **service**.

That difference decides how you stop something. End the process of a service, and systemd may start a new one at once, as it is told to keep it running.

```diagram
alt: systemd starts each service, and a service runs as one or more processes.
systemd (PID 1) -> Service: starts and watches
Service -> Process: runs as
```

## Find what is busy

```console
$ top
```

`top` shows the busiest processes, new every three seconds. Look at `%CPU` and `COMMAND`. `q` leaves. For a list that stays on the screen:

```console
$ ps aux --sort=-%cpu | head -n 4
USER   PID %CPU %MEM    VSZ   RSS TTY  STAT START   TIME COMMAND
www    812 49.7  0.1   2580  1500 ?    Rs   09:02  12:31 /bin/sh /usr/local/bin/thumbs
root   640  0.3  1.1  24100 11200 ?    Ss   09:01   0:04 /usr/sbin/exampled
root     1  0.1  1.2  22900 12700 ?    Ss   09:01   0:02 /sbin/init
```

Which service does process 812 belong to? Ask with its number:

```console
$ sudo systemctl status 812
● thumbs.service - Makes small pictures
     Loaded: loaded (/etc/systemd/system/thumbs.service; enabled; preset: enabled)
     Active: active (running) since Mon 2026-12-20 09:02:11 UTC; 25min ago
```

## Stop, start and keep it that way

| Command | What it does |
| --- | --- |
| `sudo systemctl status NAME` | Shows whether it runs, and its last log lines |
| `sudo systemctl stop NAME` | Stops it now. It comes back at the next start of the server |
| `sudo systemctl disable NAME` | Keeps it from starting at the next start. It goes on running now |
| `sudo systemctl disable --now NAME` | Both |
| `sudo systemctl restart NAME` | Stops and starts it, so that it reads its settings again |
| `sudo systemctl enable --now NAME` | Starts it now and at each start |

For a process that is no service, `kill PID` asks it to end. `kill -9 PID` ends it by force, without a chance to save. Try the first one first.

## Read why a service fails

`systemctl --failed` lists services that gave up. One that systemd starts again and again does not appear there: its status says `activating (auto-restart)`.

What a service prints goes to the **journal**:

```console
$ sudo journalctl -u thumbs -n 20
Dec 20 09:01:58 files thumbs[790]: cannot start: no such folder /srv/pictures
Dec 20 09:01:58 files systemd[1]: thumbs.service: Main process exited, status=1/FAILURE
```

`-u` names the service, `-n 20` takes the last 20 lines, and `-f` follows new ones. Read from the bottom up until you find a line of the program itself. It usually names the file or the setting that is wrong.

Then change that setting, restart the service and look at its status again.

> [!TIP]
> Copy a settings file before you change it, for example `sudo cp mail.conf mail.conf.old`. Then you can always go back.
