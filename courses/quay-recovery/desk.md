## Keep the next sailing moving

North Quay Ferries needs a reliable vehicle manifest before it clears the ramp. The investigation found an unapproved addition to `ManifestEditors`. The account `relief.temp` is a direct member of that global security group. The shift lead, `lead.park`, is an approved editor. Dispatch asks whether to turn off editing for everyone while the directory team investigates. What would that cost the next sailing?

In **Notebook**, use **Notes** for your evidence. Record the proposed scope, owner and acceptance evidence. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes here and four to six minutes per lesson for reading and written decisions. You should be able to read a directory map and an event record and distinguish signing in from permission to edit. All case records here are fictional, layered over Game of Active Directory (GOAD) at commit `74af01eb9916e524557b3e73f390cb670f403ea1`. Work from the supplied exhibits.

Start with the incident, [admin separation](#privilege) and service and local identities. Next, [find legacy dependencies](#authentication), design a policy pilot and evaluate the audit trail. Finally, [select the recovery scope](#recovery), rehearse reopening and take the five-question quiz. Allow about eight minutes for the quiz.

## Turn the incident into a narrow work order

Active Directory Domain Services (AD DS) can tell you who belongs to a group. The file server decides which requests its share and file permissions allow. A member-added record and a roster can establish the change and current membership. Establishing that a manifest changed takes file or application evidence. Keep the two claims separate in the incident record.

| Supplied case fact | What to preserve or test |
| --- | --- |
| `relief.temp` is an unapproved direct member of `ManifestEditors` | Preserve the membership evidence and approval record. Seek authorization for the specific membership removal and review account retirement separately. |
| `lead.park` is the approved editor | Keep a positive test for editing through the normal application path. |
| Mina reads through `Dispatch` and `ManifestReaders` | Keep a positive read test and a denied-write test. |

**Least privilege** means granting only the access an identity needs for its assigned task, for the time it needs it. A group that confers edit access still needs a business owner, an approval record and a review date. Give routine readers a read path and keep both reader and editor groups out of server administration.

### Write the acceptance tests

Work through Mina's row. Use a sample manifest, the normal share path on `castelblack` and a fresh session. Reading should succeed and a test write should be denied. Record both operations separately. The same person can get different decisions for different operations.

Now write one positive test for `lead.park`. Then write one test for the unauthorized edit path and state what you would need to check if the account has already been disabled. Explain what evidence you would need to claim that any past sailing record was changed. Keep your answers for the verification lesson.

Further reading on application and resource permissions. [Microsoft access control overview](https://learn.microsoft.com/en-us/windows/security/identity-protection/access-control/access-control)
