## Review one approved relationship

North Quay Ferries dispatch asks whether a partner scheduler could open an archived sailing manifest. The directory team has an approved ticket for one part of that question. On `kingslanding.sevenkingdoms.local` (DC01), check the local directory record for the one named partner, `essos.local`. The ticket expects a bidirectional forest trust. What could you tell dispatch after verifying that record?

In **Notebook**, use **Notes** for your evidence. Record the trust direction, a prediction and the evidence you would use to check it. Choose **Add to report** to copy all notes into your private **Report**. Your Range work is graded through the Course.

Allow five minutes for the case and 15 minutes for the [practical](#verify-trust) after the Range is ready. You should be able to open Windows PowerShell and run a block of commands. North Quay and its manifest are fictional. The Range provides directory services only.

## Follow the two trust relationships

An Active Directory **domain** is a named part of the directory. A **forest** groups one or more domains that share a directory structure. The first domain is its forest root.

```diagram
alt: North and Seven Kingdoms share a forest through a parent-child trust. The Seven Kingdoms and Essos forest roots are joined by a forest trust. The archive has its own read permission decision.
North child -- Seven Kingdoms root: parent-child trust
Seven Kingdoms root -- Essos root: forest trust
Essos root -> Archive read gate: separate permission
```

- **Parent-child trust.** When `north.sevenkingdoms.local` joins the Seven Kingdoms forest as a child, Active Directory creates a two-way, transitive trust with its parent. Transitive means eligible authentication paths can continue through related domains in the forest.
- **Forest trust.** Seven Kingdoms and Essos are separate forests. Their trust is configured between the roots. Bidirectional means either forest can accept identities from the other, subject to its authentication rules. Forest transitivity can extend the path to eligible domains within the two forests. A third forest would need its own approved relationship. In Active Directory terminology, an **external trust** is a different, nontransitive trust between specific domains.
- **Resource authorization.** A service uses an authenticated identity to decide whether it can perform a specific action, such as reading an archive. The archive owner's permissions control that decision.

## Work through the manifest question

**Supplied classroom case.** An Essos archive holds the manifest. A scheduler's account belongs to the North child domain. Assume the forest trust is in place, the Essos server accepts the scheduler's sign-in, and the archive owner confirms that the scheduler has no read grant.

Trace the identity from North through its parent in the Seven Kingdoms forest. The forest trust gives Essos a route to recognize that identity. At the last gate the archive denies the read because the scheduler lacks permission.

**Range observation.** On DC01, the local domain read supplies the domain, its forest, and the domain object's unique identifier (GUID). The named trust read supplies the direction, the forest transitivity setting, and a separate GUID for the local trust object. If both observations match the ticket, report that DC01 shows a bidirectional, forest-transitive configuration for Essos. The partner's configuration, successful sign-ins and manifest access remain unverified. Keep any discrepancy within the ticket by reporting it to the instructor.
