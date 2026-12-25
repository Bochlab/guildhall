# Sort the inbox

Sam moved to another team this morning. What Sam worked on is in `/srv/inbox`, and three files in there still matter:

- `ledger.txt`, somewhere in a folder of a folder
- a hidden file at the top of the inbox
- a file whose name begins with a dash

**Your goal:** find all three, then leave them in order for the next person.

## Find

Launch the Range, open the Kali desktop and start a terminal. Each of the three files holds one secret. Type each secret as your answer. Every Range has its own.

## Sort

Leave the inbox as it is and work with copies. When you are done, your home folder holds this:

```text
/home/kali/sorted
├── finance
│   └── ledger.txt
└── people
    ├── guest-list.txt
    └── handover.txt
```

`handover.txt` is the hidden file and `guest-list.txt` the one with the dash, each under a name that people can find.

Then keep the finance folder to yourself: nobody but you may open it.

## Pack

Pack the whole `sorted` folder into `/home/kali/sorted.tar.gz`, so that it can be sent in one piece.

## Points

Press **Submit** as often as you like: your best result counts. 70 of the 100 points pass. Stuck on a Check? After a Submit you can open its hints, one at a time. They cost no points.

> [!TIP]
> `man find`, `man cp` and `man tar` are on the desktop. Search in a manual page with `/`, and leave it with `q`.
