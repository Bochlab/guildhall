## Keep the sailing on schedule

At 06:20 the dispatch desk opens today's manifest. The archive must still supply the final vehicle count, and the replacement desk must be ready for the evening crew. The security team has one review window. A note from Operations says “delegation approved.” Which delegation, for whose work, and on which machines or records?

In **Notebook**, use **Notes** for your evidence. Record the owner, action, scope and missing evidence for each decision. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes. Bring basic Windows, networking and familiarity with directory groups, access control and service sign-in. The work takes two 75-minute classes and about 45 minutes independently. Work from the supplied records. You can complete the Course in Guildhall without starting either lab.

## Choose an optional Range

Select **Range** in the lower right to launch either exercise while you read. Reopen it to see progress and connect. For directory permissions, choose [GOAD-Light](#directory-lab) to compare two grants and verify the member server’s domain. For file permissions, choose [MINILAB](#practice) to narrow a report reader’s grant. Submit in the selected Range Unit for feedback. Neither practice changes your Course result or Campaign grade.

## Place the records

The pinned GOAD topology has a forest root at `sevenkingdoms.local`, with controller `kingslanding`, and a child domain `north.sevenkingdoms.local`, with controller `winterfell` and member `castelblack`. A separate forest has root `essos.local`, controller `meereen` and member `braavos`. [Pinned DreadGOAD topology](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/GOAD/data/config.json).

North Quay Ferries, its staff, applications and every exhibit in this elective are a synthetic overlay. In the overlay, `castelblack` hosts the Manifest SQL instance, and `braavos` hosts Archive SQL. The topology tells you where the hosts belong. The exhibits supply all the service relationships, approvals and test results you may assume. An explicit application link in a record supplies no evidence about a forest trust.

```diagram
alt: Mina asks the Manifest Desk application for today's manifest. The application talks to Manifest SQL. A separate reporting process uses the Archive SQL link.
Mina -> Manifest Desk -> Manifest SQL: dispatch request
Manifest SQL -> Archive SQL: reporting link
```

Treat the arrows as different authorizations. The Desk mediates Mina's request. The reporting process has its own login and archive scope. A successful dispatch read answers only the dispatch question.

## Open the review

Record the requester, effective principal, operation, target, approving owner and observation time. Add a line for who can change that arrangement. If two rows use the same word for different principals, give each principal its own row. Before opening the [case file](#case), write one reason the database team and the directory team might read “delegation approved” differently.
