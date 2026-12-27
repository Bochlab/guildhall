## Compare the batch references

Allow six minutes to mark the exhibits. All times are academy local time on the same exercise day. These are curated synthetic excerpts. The labels describe what each owner recorded. C1 states the intended policy.

### E1 · Assignment and release register

- **07:20, Dispatch Staffing.** `NINJA\Noor` is on approved dispatch duty through 10:00. `NINJA\Evan` is off duty and has no portal view entitlement.
- **07:26, Academy Training Records.** Batch 42 is the current approved roster with 18 rows. Batch 41 also had 18 rows. One trainee’s boarding status changed between batches.

### E2 · Academy Web, portal request record

| Request | Identity and operation | Result |
| --- | --- | --- |
| `R-12`, 07:31 | `NINJA\Noor` views the roster | Windows identity accepted, portal view approved, web status 200, body shows batch 42 with 18 rows |
| `R-13`, 07:32 | `NINJA\Evan` views the roster | Windows identity accepted, portal role rejects view, no roster shown |
| `R-14`, 07:33 | `NINJA\Noor` uses the roster edit action in a recorded policy check | Portal role rejects edit |

Academy Web’s configuration summary identifies the portal worker as `ACADEMY\svc-board` and the scheduled publisher as `ACADEMY\svc-export`. These are distinct configured domain service accounts. The portal uses its own service identity for database reads. The publisher has a separate job identity. The downstream excerpts give the identities actually evaluated.

### E3 · Academy Data Services, database excerpts

| Reference | Effective database context and operation | Observed result |
| --- | --- | --- |
| `R-12`, 07:31 | Login for `ACADEMY\svc-board` maps to a database user with a role permitting read on `MorningRoster` | View read for batch 42, 18 rows |
| `P-42`, 07:34 | Login for `ACADEMY\svc-export` maps to a distinct database user with the same scoped read | View read for batch 42, 18 rows |
| 07:34 access review | Each service’s effective access to the underlying qualification table | Update denied for both. The separate editor workflow is outside this review |

### E4 · Archive Services, publisher handoff

- **07:34, share receipt for `P-42`.** `ACADEMY\svc-export` was recognized over Server Message Block (SMB), the Windows file sharing protocol. The existing share permission `Change` admitted the requested file write at the share layer.
- **07:34, file access result for `P-42`.** On `BoardingCopy.csv`, the publisher’s effective New Technology File System (NTFS) permission was Read. The requested Write data operation was refused at the file layer.
- **07:36, independent reviewer receipt for `P-42`.** The Archive Services reviewer could open `BoardingCopy.csv`. It contained batch 41 with 18 rows.

### E5 · File policy excerpt

For the publisher, the file owner’s review confirms that the complete applicable grants for the named operations are Change at this share and Read on the target file. A differently named file in the same share, `InstructorNotes.csv`, has no applicable publisher write grant. The independent reviewer’s role permits reading `BoardingCopy.csv` at both layers. Permissions for other actors and operations are outside this excerpt.

## Read a receipt narrowly

An operations note says “Both screens show 18 rows.” In a prior reconciliation, two loads had the same size and different contents. The batch field lets a reviewer distinguish those loads.

Without diagnosing yet, mark one evidence line that describes the user, one that describes a program and one that describes the copy actually opened. Which two records have the same reference and different kinds of information? [Check how far the evidence goes](#correlation-check).
