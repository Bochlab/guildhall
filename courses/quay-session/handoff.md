## Close a second dispatch call

After the 06:10 leaves, another authorized clerk, Leena, reports that the current manifest opens but the archived copy does not. The two paths start with `\\castelblack.north.sevenkingdoms.local\Manifests` and end with `Current\0610.csv` and `Archive\0610.csv`. Decide which evidence changes the diagnosis before asking Leena to interrupt her work.

## Read the intake evidence

The path belongs to the file service on `castelblack`. In both requests the server accepts Kerberos and reports the same network context for Leena, with ManifestReaders enabled. The supervisor has approved dispatch access to the current manifest. The call contains no approval for archive access. The share permits ManifestReaders Read.

| Relevant file evidence | Current `0610.csv` | Archive `0610.csv` |
| --- | --- | --- |
| Parent rule | ManifestReaders Read to files | ManifestReaders Read to files |
| File inheritance | On | Off, no copied reader entry |
| File DACL | Inherited ManifestReaders Allow Read | Explicit ArchiveCustodians Allow Read |
| Observed action | Leena reads the file | Leena’s Read is denied |

For this exercise, the exhibit lists all permissions and token groups relevant to this request. A worked intake sentence might read, “Leena’s Kerberos service connection succeeded for both reads, which lets me compare the file decisions separately.” This sentence uses the server’s observation and narrows the next step without changing either access rule.

### Write the handoff

Allow eight minutes for the written handoff after reading the page. Use four short entries.

1. Predict Leena’s effective Read for each file. Identify the share result and the decisive file entry or missing entry.
2. Explain what a fresh sign-in would change if the server had stale membership. Decide whether the supplied evidence supports a retry as the next step.
3. Give the archive owner one question to resolve before any change. Explain why a folder-level permission display can mislead an operator about this file.
4. Give one positive access check and one negative access check for the owner’s accepted outcome. Specify whose session, which path and which operation for each. Use the supplied approval scope.

### Check the quality of the explanation

Someone writes “the share is broken because archive access is denied.” Point to the evidence that locates the narrower decision. Then reread your handoff. Have you named which permissions apply to the specific file, explained the difference between an observation and an approval, and verified that intended access and restrictions both hold? For an independent comparison, ask a peer to find one sentence that outruns the evidence and rewrite it. If you are working alone, cover the outcome row and derive both results from the other rows before comparing.

When a remote Effective Access report omits share data, Microsoft shows how to spot that limitation. Find the specific warning before [working the final Quiz](#quiz). [Effective access on remote resources](https://learn.microsoft.com/en-us/troubleshoot/windows-server/windows-security/access-checks-windows-apis-return-incorrect-results)

### Access trace

Use your four entries to prepare an **Access trace**. Trace one request from Leena through the enabled group, share and exact file. Then change just the file and show where the outcome changes. Earn two points for the chain, two for a supported allow and refusal, and one for a limit on your conclusion.

Use **Report** to prepare your access trace. **If assigned a portfolio**, copy the redacted **Access trace** from **Report** below your **Directory map** in Learn’s **Campaign assessment**. Choose **Submit portfolio** and confirm. The new text replaces your earlier submission, so check both headings before you confirm. If your trace recommends a change, make clear who would have to authorize it.
