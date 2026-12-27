## Write the right next to the task

Allow six minutes. Desk Support needs to restore access after a verified help call. It also has an explicit reset grant on the Manifest Desk identity in D1. What would keep support working while closing the service-account exception?

A discretionary access control list (DACL) is the part of a security descriptor that governs access. Each access control entry (ACE) names a principal, rights and, when applicable, a specific property, operation or object class. Effective authority takes group membership and inheritance into account, alongside the target, applicable allow and deny entries, and ownership. An explicit grant can remain after the parent grant changes. A line exported from a list of grants is one input to that calculation.

| Right shown | Question for the owner |
| --- | --- |
| Reset Password (ForceChangePassword) | Which staff objects support verified reset, and where does a service identity fall outside that task? |
| GenericWrite | Which writable properties or validated writes are available here, and which ones does the job need? |
| GenericAll | Who needs broad control on this specific user or computer class, and what task justifies it? |
| WriteDacl | Who may change grants on this object? |
| WriteOwner | Who may change ownership within applicable rules, and what authority would the resulting owner have? |
| AddMember or AddSelf | Who may write group membership, and who may perform the more limited validated self-membership operation? |

Having rights to a computer object is a directory matter. Windows host rights need their own evidence. An owner ordinarily has implicit ability to read and modify the object's DACL, subject to applicable ownership rules and restrictions. The owner field and permission-change rights deserve separate entries in your review. A validated write for self-membership applies constraints and can add or remove oneself. A direct write to the member attribute is broader.

### Work one control

For D1, retain the scoped staff reset and remove the service-user exception under Identity's approval. Ask for post-change effective results for an authorized staff reset and a refused service-user reset with the same support identity. Request the service account's group and inheritance evidence too. The case receipt can report the outcome without including a password.

### Hand Identity three decisions

1. In D2, name the two grants that must be addressed and propose a bounded grant for Profile Clerks.
2. In D3–D4, draw who has authority over the approving group, who can change the roster itself and who can add only themselves. Include the retired nested membership. Give Identity one evidence request that distinguishes a change in recorded ownership from a change in group membership.
3. In D5, separate approved asset maintenance, ordinary machine self-maintenance and broad computer-object control. Choose the scope for the replacement grant and one neighboring computer where the expected result differs.

Read [Microsoft's directory rights definitions](https://learn.microsoft.com/en-us/windows/win32/api/iads/ne-iads-ads_rights_enum) and [Reset Password schema reference](https://learn.microsoft.com/en-us/windows/win32/adschema/r-user-force-change-password). Then [review policy and recovery](#policy).
