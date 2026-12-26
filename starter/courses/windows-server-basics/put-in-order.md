# Put the server in order

The server `office` is yours from today. The person before you left a list of what is open.

Launch the Range and open its desktop. You are `localuser`, with the password `password`. Start PowerShell with **Run as administrator**.

## What is open

1. **Orders that were lost.** The order program writes to `C:\Office\Logs\orders.log`. Put every line marked `ERROR`, and no other, into `C:\Office\errors.txt`, so that the shop can call those customers.
2. **A new colleague.** Robin starts today and writes reports. Make a local account named `robin`, and add it to the group `Editors`, which exists.
3. **The reports folder.** Members of `Editors` should be able to read, change, add and delete files in `C:\Shares\Reports`. They should not have full control.
4. **Nobody can print.** The print service, `Spooler`, does not run. Start it, and see to it that it starts with Windows from now on.
5. **The server is slow.** Something keeps a processor busy: an old search indexer that nobody needs any more. Stop it, and make sure that it does not come back.
6. **The nightly copy fails.** The program `Office Copy` reports its failure to the Application log, again and again. Its message holds a **support code** for the help line. Type that code as your answer.
7. **The Reports site.** The script `C:\Office\Programs\reports-site.ps1` runs a small website on this server. Find out on which **port** it listens, and type the number as your answer.
8. **Visitors.** The site should open from other machines too. Add a rule to the firewall that lets visitors in on that port, and on no others.

You can do them in any order, with PowerShell or with the mouse. Press **Submit** as often as you like. It shows which ones are done, and after that you can open hints for the others. They cost no points.

> [!TIP]
> The office's scheduled tasks lie in a folder of their own, `\Office\`. Read what each of them does before you stop one.
