## You are the new administrator

A small company has one Linux server, `files.guild.test`. The person who looked after it has left. From today it is yours, and it is not in good shape.

In this Course you learn the commands that every administrator uses each day, and then you put that server in order. You need no experience with Linux.

```diagram
alt: You work on the desktop in your browser and reach the server over SSH.
Your browser -> Kali desktop: screen
Kali desktop -> files.guild.test: SSH
```

## Start your Range now

It takes about five minutes to build, so begin with it and read on meanwhile:

1. Open [Take over the server](#take-over), a later unit of this Course.
2. Press **Launch**.
3. **Read on** brings you back here.

Once it runs, try each command of the lessons on the server as you read. You cannot break anything for good: **Reset** puts the Range back as it was at the start.

## Sign in to the server

On the Kali desktop, open a terminal and type:

```console
$ ssh ops@files.guild.test
```

The first time, SSH asks whether you trust this server. Type `yes`. Then type the password, `guildhall`. Nothing appears while you type a password: that is normal.

You now give commands to the server, not to the desktop. The start of the line tells you where you are:

```text
ops@k3x9qa-files:~$
```

| Part | Meaning |
| --- | --- |
| `ops` | The account you use |
| `k3x9qa-files` | The machine you are on. Yours has other letters in front |
| `~` | The folder you are in. `~` is short for your home folder, `/home/ops` |
| `$` | An ordinary account. The account that may do everything, `root`, has `#` here |

`exit` signs you out and brings you back to the desktop.

> [!IMPORTANT]
> Look at the start of the line before each command that changes something. Many accidents are the right command on the wrong machine.

## Find help without leaving the terminal

Nobody knows every option by heart. `man` shows the manual of a command, and `--help` a short summary:

```console
$ man ls
$ ls --help
```

In a manual, the arrow keys move, `/word` searches, `n` goes to the next match, and `q` leaves.
