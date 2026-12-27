## Give the help desk one job

The sailing supervisor wants the help desk to reset passwords for seasonal clerks. A policy maintainer also asks to update the relief screen timeout. The request form gives both one label, “manage dispatch.” Which objects and operations would you approve for each?

Allow five minutes. Start with the affected object and the requested operation, then find the entry that applies.

## Read permission by object

An **access control list** (ACL) describes permissions on an object. A **discretionary access control list** (DACL) holds allow and deny entries. An **access control entry** (ACE) identifies a user or group, the permitted or denied operation, and, for inheritable entries, which descendants can receive it. Effective rights depend on the caller's security context, the ACEs that apply to the exact target and operation, and the order of those entries. Directory ACEs can distinguish object types and attributes, such as a user object versus a group's membership field.

Consider the table as a simplified rights export. It lists all entries relevant to the exercises. Each group is distinct and there are no overlapping memberships or deny entries.

### Exhibit D1

| Who and scope | Documented allow |
| --- | --- |
| Relief Help Desk, Seasonal OU | Reset passwords on descendant user objects |
| Policy Maintainers, Relief Screen GPO | Edit settings on this GPO |
| Site Policy Owners, Relief OU | Manage Group Policy links at this OU |
| Dispatch Group Stewards, Dispatch group | Change membership of this specific group |

A clerk in Seasonal can get a password reset from Relief Help Desk through the inherited entry. If the clerk moves to a sibling OU, check the new object's effective permissions. The grant in this exhibit follows the Seasonal subtree. The Help Desk's job title grants no extra rights.

Policy Maintainers can change the timeout in Relief Screen. Site Policy Owners can manage where GPOs link at Relief, including link order and inheritance settings there. If Relief Screen is also linked to another OU, an edit can affect that second scope too. A careful approver compares the entire link list with the intended audience.

For a guided review, name the one row that transfers authority over a group and describe one business effect of adding a member to Dispatch. The manifest read role depends on its nesting in ManifestReaders.

Now the supervisor asks for Relief Help Desk to “manage all” at the parent of Seasonal, which also contains permanent staff and role groups. Write a narrower approval with the right, target class, scope, and owner. Give one permitted case and two cases that must be denied. Which record would you compare if a group membership change appeared under the help desk's remit?

Read [Microsoft's Delegation of Control overview](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/delegation-control-wizard) for task and object-type scoping, and [the access check walkthrough](https://learn.microsoft.com/en-us/windows/win32/secauthz/how-dacls-control-access-to-an-object) for how allowed and denied entries are evaluated.
