# A week in the domain

You are the administrator of `guild.test`. Launch the Range and open the desktop of the member server, whose name ends in `-admin`.

## Sign in to the domain

The desktop may already show `localuser`. That account exists on this server only and cannot change the domain. So sign out, choose **Other user** and sign in with:

- Name: `GUILD\domainadmin`
- Password: `password`

Start PowerShell with **Run as administrator**. The name of the domain controller, which the DNS tools ask for, is in `$env:LOGONSERVER`, behind the two backslashes. `(Get-ADDomainController).Name` shows it too.

## Monday: a new team

1. The company gets a sales team. In the unit `Office`, make a new unit named `Sales`.
2. Robin Hale is its first member. In the unit `Sales`, make the account `robin.hale`, enabled, with a password of your choice.
3. Make a global group named `Sales` in the same unit, and put `robin.hale` into it.

## Tuesday: a folder for them

4. The folder `C:\Shares\Sales` on this server is shared already. Give the group `Sales` the right to modify it and all that is in it.

## Wednesday: the telephone rings

5. Mia Ito from accounting is back after a long absence and cannot sign in with `mia.ito`. You have checked that it is really her. Give her a new password, let her sign in again, and see to it that she must choose a password of her own when she does.

## Thursday: a look at the powerful

6. Only `domainadmin` and `Administrator` belong in **Domain Admins**. Somebody else is in there. Take that account out of the group.

## Friday: two rules for all

7. Make a Group Policy that sets the **Screen saver timeout** to ten minutes (600 seconds) or less, and link it to the unit `Office`. For a screen that really locks, add the two settings beside it that the lesson names. The Check reads the time only.
8. People should find this server under the name `files.guild.test`. Make that name in DNS.

Press **Submit** as often as you like. It shows which ones are done, and after that you can open hints for the others. They cost no points.

> [!TIP]
> Try your work as Robin: `runas /user:GUILD\robin.hale powershell` opens a window with Robin's rights. Can Robin write a file into `C:\Shares\Sales`?
