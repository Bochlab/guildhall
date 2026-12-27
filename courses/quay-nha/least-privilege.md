## Change the required operation

Allow five minutes to read and ten minutes to draft a change proposal. Academy Web asks for an account “that can get the whole job done.” Use [C1](#contract) to specify what that job requires. Include the effect of a broader grant on the same share.

**Least privilege** gives each principal the operations and scope necessary for its work. Express a grant in terms the resource owner can verify. For a database role, name the view and the read operation. For a network file write, name the service, share, exact file and file operation. Take account of the rights already in effect.

```diagram
alt: A network file operation is evaluated at the SMB share and then at the NTFS file. Both layers must allow the requested operation.
Service request -> SMB share: share permission
SMB share -> NTFS file: file permission
```

The diagram is about an individual requested operation. In this case, the share permission admits the write and the target file’s permission can still refuse it. The same access check recurs for a different file, using that file’s effective rules. If a right is absent from the applicable grants, the operation can be refused without an explicit deny. Where an entry is inherited, inspect its effect on the actual file.

### Review a narrower repair

A maintenance reader can enter a share and read a general index. It needs to open the individual inspection record as well. The existing share rule covers read, but the file rule on that individual record grants no read to the service. The owner can add the required file read on the single record and check that the adjacent staff report remains beyond the service’s access. That preserves the two owners’ ability to tell which layer was responsible.

### Specify and review the grant

Write a short proposal with the accountable team, service identity, resource, exact operation and reason. Identify which evidence places the failure there. State the result you expect on both the target file and the neighboring file. Then describe which access record that team would preserve to support rollback and what condition would trigger a return to the previous approved permission state.

Exchange proposals with a partner. Ask whether the proposed change also gives the service an unrelated read or write, whether a new identity obscures responsibility, and whether the existing share rule already admits the operation. If the process were changed to replace a file rather than update an existing file, explain what work the owners would need to reassess.

Further reading on object-level permissions and inheritance. [Microsoft Learn on Windows access control](https://learn.microsoft.com/en-us/windows/security/identity-protection/access-control/access-control).
