# Take over the server

You look after `files.guild.test` from today. The person before you left a list of what is open.

## Get in

Launch the Range, open the Kali desktop and start a terminal:

```console
$ ssh ops@files.guild.test
```

The password is `guildhall`, also when `sudo` asks.

## What is open

1. **Orders that were lost.** The order program writes to `/srv/logs/orders.log`. Put every line marked `ERROR`, and no other, into the file `errors.txt` in the home folder of `ops`, so that the shop can call those customers.
2. **A new colleague.** Robin starts today and writes reports. Make an account named `robin`, and add it to the group `editors`, which exists.
3. **The reports folder.** Members of `editors` should be able to read, add and change files in `/srv/reports`. Everybody else should have no access to it.
4. **The server is slow.** Something keeps a processor busy: an old search indexer that nobody needs any more. Stop it, and make sure that it does not come back.
5. **The Reports site is down.** The service `reports` should show the reports folder on port 8080. Its log says what is wrong, and also holds a **support code**: type that code as your answer. Then repair the site.
6. **The disk fills up.** Somewhere under `/var/lib/office` lies a forgotten temporary export of several gigabytes. Delete it. The order database in the same place must stay.
7. **A missing tool.** Colleagues ask for the program `tree`, which draws a folder as a tree. Install it.

You can do them in any order. Press **Submit** as often as you like. It shows which ones are done, and after that you can open hints for the others. They cost no points.

> [!TIP]
> To see the Reports site as a visitor does, run `curl http://localhost:8080/` on the server, or open `http://files.guild.test:8080/` in the browser of the Kali desktop.
