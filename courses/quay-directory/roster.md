## The job changed. What else should change?

Mina has moved from ticket sales to dispatch. Payroll needs her history, the help desk needs to manage her account and the file server needs to recognize her new duty. Take five minutes to decide which record serves each need. Use the domain names on your chart.

A **security principal** is an identity Windows can recognize in an access decision. A user, a computer and a security group each have a security identifier (SID). A service can also run under an account of its own, so a scheduled export can continue when Mina leaves. A display name is a poor key for a history of decisions. Two people can have the same one. A replacement account with the old name gets a different SID.

An **organizational unit** (OU) is a container inside a domain. Administrators can delegate management of the objects inside it and link Group Policy, which distributes settings to users or computers. A security group can receive a file permission. An OU cannot. An ordinary distribution group routes messages and does not grant Windows file access.

## Read a distinguished name

```text
CN=Mina Chen,OU=Dispatch,OU=Staff,DC=north,DC=sevenkingdoms,DC=local
```

Read left to right, from the named object through its enclosing OUs to the domain. Here CN means common name. In a directory path DC means domain component. In a machine inventory DC often means domain controller.

The object is in Dispatch under Staff. Nothing in the path proves that Mina belongs to the **group** called Dispatch. Ask for a membership record. If the two names are confusing, sketch a box around the account for its OU and draw a line to the group for membership.

## Follow one account across three decisions

Trace Mina’s account through a possible departure. Each arrow marks an access decision. Moving her account into the Dispatch OU alone leaves her sales group memberships intact.

```diagram
alt: When Mina joins, the sales manager approves ticket sales access. A transfer keeps her account but replaces sales duties with dispatch duties. At departure, the owner hands off any scheduled work and closes access while retaining the history.
Join (Ticket sales) -> Transfer (Dispatch): Replace old grants
Transfer -> Leave (Duties handed over): End remaining access
```

Suppose the transfer record shows that Mina can open the dispatch list. What is still missing? Ask her former manager which sales action should have ended. Test that prediction as carefully as the new access.

## A transfer checklist

- [ ] Preserve the original identity and record the approved change.
- [ ] Compare old and new responsibilities, including assignments that should end.
- [ ] Verify a necessary action succeeds and a retired action fails in a fresh session.

Now document a seasonal departure. Which records should be retained for an investigation? What could break if a nightly export runs as that individual? Use the [Microsoft security groups guide](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/understand-security-groups) before [mapping the permission](#nesting).
