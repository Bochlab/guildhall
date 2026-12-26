## Two people need the same folder

Jo and Kim write the newsletter together. Both must be able to change the files in `/srv/news`, and nobody else may read them before they are out. You could give both the same account, but then nobody can tell who did what, and when Kim leaves, Jo has to learn a new password.

Linux has a better answer: one **account** for each person, and a **group** for what they share.

## Become root for one command

Accounts and other people's folders are the business of `root`. Your account `ops` may borrow the rights of root for one command, with `sudo` in front:

```console
$ sudo whoami
[sudo] password for ops:
root
```

It asks for your own password, `guildhall`. "Permission denied" often means that `sudo` is missing. Do not put it before everything out of habit, though: root is not stopped by any rule, and not by your typing mistakes either.

## Make the accounts and the group

```console
$ sudo groupadd news
$ sudo adduser jo
$ sudo usermod -aG news jo
$ id jo
uid=1002(jo) gid=1002(jo) groups=1002(jo),100(users),1003(news)
```

`adduser` asks for a password and a name. The other fields can stay empty. `usermod -aG` adds the account to a group, and `id` shows the result.

> [!WARNING]
> The `a` in `-aG` means append. Without it, `usermod -G` takes the account out of every other group, `sudo` among them.

Somebody who is signed in gets a new group at their next sign-in only.

## Give the folder to the group

Each file and folder has an owner, a group and three sets of rights: for the owner, for the group and for everybody else.

```console
$ ls -ld /srv/news
drwxr-xr-x 2 root root 4096 Dec 20 09:00 /srv/news
$ sudo chgrp news /srv/news
$ sudo chmod 2770 /srv/news
$ ls -ld /srv/news
drwxrws--- 2 root news 4096 Dec 20 09:00 /srv/news
```

In `770`, each digit is one set: read counts 4, write 2, and x counts 1, which on a folder means to enter it. So `7` is all three, and `0` is nothing.

| Mode of a folder | Owner | Group | Everybody else |
| --- | --- | --- | --- |
| `755` | everything | look | look |
| `770` | everything | everything | nothing |
| `700` | everything | nothing | nothing |

The `2` in front makes new files in the folder belong to its group. Without it, a file of Jo's would belong to Jo's own group, and Kim could not change it.
