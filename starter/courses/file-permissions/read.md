## Can your teammate edit the notes?

Sam owns a file. Lee belongs to the editors group. Before asking Lee to correct a typo, Sam checks the file.

```console
$ ls -l notes.txt
-rw-r----- 1 sam editors 42 Dec 20 09:00 notes.txt
```

The first dash means this is a regular file. Read the next nine characters in groups of three.

| Who | Letters | What they can do |
| --- | --- | --- |
| Owner (Sam) | `rw-` | Read and write |
| Group (editors) | `r--` | Read |
| Others | `---` | Neither read nor write |

Use the owner set if you own the file. Otherwise, use the group set if you belong to the file's group. Everyone else uses the last set. Here Lee can read the notes, but the missing `w` in the middle set means Lee cannot edit their contents.

```diagram
alt: Linux asks two questions and then uses exactly one of the three sets.
Do you own the file? -> Owner set: yes
Do you own the file? -> Are you in its group?: no
Are you in its group? -> Group set: yes
Are you in its group? -> Others set: no
```

## Read the same permissions as digits

Each set has three positions. Read (`r`) is worth 4, write (`w`) is worth 2 and execute (`x`) is worth 1. A dash adds nothing. Add the values within each set.

Sam could set the permissions above with `chmod 640 notes.txt`. The owner gets 4 + 2, the group gets 4 and others get 0.

> [!TIP]
> For these exercises, assume ordinary user accounts, no extra access rules and a directory everyone can enter. Decide which set applies before adding up the digits.
