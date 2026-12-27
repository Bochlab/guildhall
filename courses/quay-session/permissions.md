## The network path has two gates

A supervisor can change a file while signed in at the server, yet gets a denial when making the same change from dispatch. Explain how both outcomes could follow the intended policy. Begin with the exact path and requested operation.

```diagram
alt: The SMB share must allow the requested operation. The NTFS file check must also allow it before the operation can proceed.
SMB request -> Share check: requested operation
Share check -> NTFS check: share permits
NTFS check -> File operation: file permits
```

The SMB share limits what can be done through that share. The New Technology File System (NTFS) separately protects folders and files. A network action needs permission at both layers. A local file path goes through the file system without the SMB share check. So a share with Read can limit access to reading even when NTFS permits changing file contents.

## Read the entries for this operation

A **discretionary access control list** (DACL) holds the access control entries (ACEs) that grant or deny operations. Each entry identifies a trustee by SID and applies to particular rights. For a basic access check, start with the requested rights and step through entries that apply to the object and the token. An applicable allow satisfies the rights it covers. A matching deny that covers a still-requested right denies the request. The check succeeds once all requested rights are granted. A right left ungranted at the end is implicitly denied.

An ACE can be **explicit** on the object or **inherited** from a parent. Inheritance settings determine whether an entry applies to this folder or passes to child folders, files, or both. An entry that applies to “this folder only” supplies no rights to its children. A protected child can stop receiving inherited entries. In the preferred order, explicit entries precede inherited entries. Explicit denies precede explicit allows, and denies precede allows within each inherited level. Use the actual object list and its order.

### Which entry reaches the file?

Consider two entries on the same `Current` folder. ManifestReaders may read the folder and its files. Auditors may list this folder only. For this example the file accepts inheritance and neither group has another grant.

```diagram
alt: The Current folder has two rules. ManifestReaders Read passes to 0610.csv as an inherited entry. Auditors List applies only to Current, so that entry contributes nothing to the file’s permissions.
Current -> ManifestReaders (Read): Folder and files
Current -> Auditors (List): This folder only
ManifestReaders -> 0610.csv (Inherited Read): Entry reaches file
```

An auditor can see the name in a local folder listing. Which entry permits opening the file? Neither entry permits that read for a user who belongs to Auditors alone. Now return to Mina’s network request and bring the share back into the decision.

| After a fresh session | Read | Write data |
| --- | --- | --- |
| Share `Manifests` grants ManifestReaders Read | Allowed | Ungranted |
| 06:10 file inherits ManifestReaders Read | Allowed | Ungranted |
| Effective network access with ManifestReaders enabled | Allowed | Denied |

The file inherits its reader rule from the manifest folder, whose rule applies to files. A workstation permission display can miss the share layer or resource-specific group context. Compare the supplied share and the exact file’s entries against the server-side identity. Verify the requested actions through the same path.

### Try a separate manifest

A training copy grants Proofreaders Change on the share. Its file explicitly denies Proofreaders Write data and inherits an Allow Read and Write data for Proofreaders. The deny comes first. Assume the token includes Proofreaders as enabled and the exhibit includes all relevant entries. Work out Read, Write data and a combined Read plus Write data request. Name the limiting layer and the matching entry for each denied result.

[Practise predicting access](#access-check), then compare Microsoft’s worked access checks with the inheritance rules for a child. [How AccessCheck works](https://learn.microsoft.com/en-us/windows/win32/secauthz/how-dacls-control-access-to-an-object), [ACE inheritance rules](https://learn.microsoft.com/en-us/windows/win32/secauthz/ace-inheritance-rules), [Effective access on remote resources](https://learn.microsoft.com/en-us/troubleshoot/windows-server/windows-security/access-checks-windows-apis-return-incorrect-results)
