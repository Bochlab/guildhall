## Files and text

| To do this | Type |
| --- | --- |
| Where am I? | `pwd` |
| What is here? | `ls -la` |
| Read a long file | `less FILE` |
| Watch a log grow | `tail -f FILE` |
| Lines with a word | `grep WORD FILE` |
| Count them | `grep WORD FILE \| wc -l` |
| Keep the result | `COMMAND > FILE` |
| Find a file by name | `sudo find / -name NAME` |

## Accounts and rights

| To do this | Type |
| --- | --- |
| New account | `sudo adduser NAME` |
| Add it to a group | `sudo usermod -aG GROUP NAME` |
| Show its groups | `id NAME` |
| Give a folder to a group | `sudo chgrp GROUP FOLDER` |
| Group only, shared folder | `sudo chmod 2770 FOLDER` |

## Processes and services

| To do this | Type |
| --- | --- |
| What is busy? | `top` |
| Which service is this process? | `sudo systemctl status PID` |
| Stop it for good | `sudo systemctl disable --now NAME` |
| Read its log | `sudo journalctl -u NAME -n 50` |
| Read settings again | `sudo systemctl restart NAME` |

## Space and packages

| To do this | Type |
| --- | --- |
| How full are the disks? | `df -h` |
| Which folder is big? | `sudo du -h --max-depth=1 FOLDER \| sort -h` |
| Which files are big? | `sudo find FOLDER -type f -size +500M` |
| Fetch the list of programs, before you install one | `sudo apt update` |
| Install a program | `sudo apt install NAME` |

## Before you change something

- [ ] Am I on the right machine?
- [ ] Do I have a copy of the file?
- [ ] How will I see that it worked?
