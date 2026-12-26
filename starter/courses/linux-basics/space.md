## "No space left on device"

When a disk is full, programs fail in strange ways: a database stops, a log ends in the middle of a line, nobody can sign in. Find out where the space went before you delete anything.

## From the whole disk to one file

`df` shows how full each disk is. `-h` writes sizes for people:

```console
$ df -h /
Filesystem      Size  Used Avail Use% Mounted on
/dev/sda1        58G   55G  0.2G 100% /
```

`du` adds up folders. Start high, and go down into the biggest one:

```console
$ sudo du -h --max-depth=1 /var | sort -h | tail -n 3
410M	/var/cache
2.1G	/var/lib
2.6G	/var
```

Or ask for every file above a size:

```console
$ sudo find /var -type f -size +500M
/var/lib/shop/video-backup.tar
```

Before you delete a file, ask three questions: what is it, who uses it, and is there a copy? `ls -l` shows its age and owner. Names such as `tmp`, `cache` or `old` are a hint, not a proof. The biggest file can just as well be the database.

```console
$ sudo rm /var/lib/shop/video-backup.tar
```

> [!CAUTION]
> `rm` has no recycle bin. Give it the whole path, read the line once more, and only then press Enter.

## Install a program

Debian gets its programs as **packages** from a trusted source, with `apt`:

```console
$ sudo apt update
$ apt search htop
$ sudo apt install htop
```

| Command | What it does |
| --- | --- |
| `sudo apt update` | Reads the newest list of packages. It installs nothing |
| `sudo apt install NAME` | Installs a package and what it needs |
| `sudo apt upgrade` | Brings all installed packages up to date |
| `sudo apt remove NAME` | Takes a package away |

Packages from `apt` are signed and get security updates. A program that you download from a website by hand has neither, so look for a package first.
