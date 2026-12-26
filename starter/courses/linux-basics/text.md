## A log with 600 lines. Which ones matter?

On a server, nearly everything is text: settings, logs, lists of accounts. So the first skill is to move around, look into files and pick out the lines you need.

## Move around

```console
$ pwd
/home/ops
$ cd /srv
$ ls -l
drwxr-xr-x 2 root root 4096 Dec 20 09:00 logs
drwxr-xr-x 2 root root 4096 Dec 20 09:00 reports
```

`pwd` says where you are, `cd` goes somewhere else, and `ls -l` lists what is there. A path that begins with `/` starts at the top of the machine. Any other path starts where you are now.

Some folders you meet on every Linux server:

| Folder | Holds |
| --- | --- |
| `/etc` | Settings, as text files |
| `/home` | People's own folders |
| `/var` | What changes while the server runs: logs, caches, databases |
| `/srv` | What the server offers to others |

> [!TIP]
> Press the Tab key after the first letters of a file or command, and the shell completes it. The up arrow brings back earlier commands.

## Look into a file

| Command | Use it for |
| --- | --- |
| `cat notes.txt` | A short file, all at once |
| `less notes.txt` | A long file, page by page. `q` leaves |
| `tail -n 20 notes.txt` | The last 20 lines, where a log has its newest entries |
| `tail -f notes.txt` | The same, and new lines as they arrive. Ctrl+C stops |
| `nano notes.txt` | Change a file. Ctrl+O saves, Ctrl+X leaves |

## Pick out lines

`grep` prints the lines of a file that hold a word:

```console
$ grep ERROR /srv/logs/mail.log
2026-11-03 08:14 ERROR message 77 was refused
2026-11-05 19:52 ERROR message 91 was refused
```

Capital letters count. `grep -i error` ignores them, and then it also finds lines such as `INFO finished, 0 errors`, which report that all is well. Look at what you found before you trust it.

## Join commands, and keep the result

The sign `|`, called a pipe, hands the output of one command to the next. `wc -l` counts lines:

```console
$ grep ERROR /srv/logs/mail.log | wc -l
2
```

The sign `>` writes the output into a file instead of showing it:

```console
$ grep ERROR /srv/logs/mail.log > ~/refused.txt
```

> [!WARNING]
> `>` empties a file that exists before it writes. `>>` adds to its end instead.
