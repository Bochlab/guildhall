# Owners and permissions

Every file has an owner, a group, and three sets of permissions: for the owner, the group, and everyone else. `ls -l` shows them as letters: `r` to read, `w` to write, `x` to run.

`chmod` changes them. Each set is a digit, the sum of 4 (read), 2 (write) and 1 (run), so `chmod 640 notes.txt` lets the owner read and write, the group read, and no one else anything.
