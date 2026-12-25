| Letter | Worth | On a file |
| --- | --- | --- |
| `r` | 4 | Read its contents |
| `w` | 2 | Change its contents |
| `x` | 1 | Run it |

## Which set applies

1. You own the file: the first set.
2. You belong to its group: the second set.
3. Everyone else: the third set.

## Modes you meet often

| Mode | Letters | Who can do what |
| --- | --- | --- |
| `600` | `rw-------` | Only the owner reads and writes |
| `640` | `rw-r-----` | The group reads too |
| `644` | `rw-r--r--` | Everyone reads |
| `755` | `rwxr-xr-x` | Everyone reads and runs, the owner writes |

```console
$ ls -l notes.txt
-rw-r----- 1 sam editors 42 Dec 20 09:00 notes.txt
$ chmod 644 notes.txt
```
