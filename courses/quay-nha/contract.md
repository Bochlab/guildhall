## Decide what the academy needs to see

Allow five minutes to read this release contract. It comes from Academy Training Records, which owns the roster data and approves access to it. The duty manager owns the decision to release the roster for use.

### C1 · Morning release contract

- A dispatcher with a current, approved assignment may view the roster in the portal. Academy Web enforces the portal’s roles. Dispatch Staffing confirms the operator’s roster of assigned people. Training Records authorizes their view access through 10:00.
- The board process may read the published database view `MorningRoster`. A **view** presents a defined set of data from the database. Only Training Records’ separate editor workflow may change qualification records.
- The publisher runs as a separate job. It reads `MorningRoster` and updates the contents of the academy’s existing `BoardingCopy.csv` on the archive share. The job is approved to read the existing copy to confirm its batch before writing, and to update that one file. Its task uses an in-place write on a pre-existing file. Creating files, renaming, deleting and changing permissions are outside the task.
- An Archive Services reviewer independently reads the copy and checks that its batch identifier and row count match the approved release record. The reviewer may read the copy and may attest to its contents.
- The release requires the correct current roster in the portal, an independent archive receipt for the same batch and matching totals, and evidence that the paths remain within their approved limits. Until then the duty manager can let instructors use the board for internal preparation. At 07:45, if release evidence is incomplete, the manager switches to the approved supervised paper roster for the practice sailing.

### C2 · Ownership register

| Decision | Accountable team |
| --- | --- |
| Verify operator assignment and end time | Dispatch Staffing |
| Maintain forest trust health | The two Directory Services teams, each from its own forest |
| Approve access to the roster and its release record | Academy Training Records |
| Operate the portal and publisher | Academy Web |
| Manage database permissions on the view and qualification records | Academy Data Services |
| Manage the share and file permissions, and issue the receipt | Archive Services |
| Authorize release or switch to the supervised paper process | Academy Duty Manager |

Here, **owner** in the register means the team accountable for a decision. Windows file ownership is a separate property that can affect who can change file permissions. The reviewer role describes Archive Services’ independent reading responsibility.

## Turn purpose into a boundary

If a transfer report only needs to read a single published view, its request can name that one object and that one operation. Giving the report a general database-reader role would permit more reads than the owner approved in this example. An access request should identify the actor, operation, object, purpose and accountable approver.

In **Notes**, record the publisher’s approved operations as two separate rows. Identify the host that makes each permission decision. Then draft a one-sentence reply to Noor if she asks for direct access to the archive during the delay. Use [the evidence packet](#records) to test your reasoning.
