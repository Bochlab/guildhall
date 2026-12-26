## Decide what the issuer may sign

Iona's ticket can be legitimate while the rules for new badges still need review. Allow six minutes. A certificate template defines reusable issuance rules in AD DS. Publishing a template on an enterprise CA makes that template available for issuance there. Enrollment permission allows an eligible requester to apply. Reviewing issuance requires seeing the allowed identities, how subject details are supplied, allowed uses and any approval or signature requirements in effect.

The **subject** and **Subject Alternative Name** (SAN) fields identify the entities named on a certificate. An **Extended Key Usage** (EKU) identifies an intended use, such as client authentication. Application policies likewise describe permissible applications of the certificate. The business owner must justify each approved use, and the relying service supplies evidence of what it accepted.

### B. Harbor's signed template review extract

| Record | Published template | Effective rules at 14:20 |
| --- | --- | --- |
| B1 | Relief Badge | Broad staff enrollment. Authentication purpose. Subject details supplied by requester. Automatic disposition. |
| B2 | Workshop General | Workshop staff enrollment. Any Purpose EKU. Automatic disposition. Business owner documents a single internal document-signing use. |
| B3 | Desk Agent | Named Badge Agents group can obtain agent certificates. The approval extract shows no independent target restrictions in force. The approved requirement limits agent service to relief badges for supervised new starters. |
| B4 | Cart Label | Vendor-support group enrollment. No EKU. The approved use inventory lacks an entry for the issued profile. |
| B5 | Relief Badge template object | Terminal Support can effectively change the template through a containing group. Its approved task is viewing published rules. |
| B6 | Harbor CA subject policy | Central CA policy accepts requester-provided alternative-name attributes. The approved policy says the issuer controls identity details for badge authentication profiles. |

Template subject control and CA-wide subject policy are separate reviews. For badge authentication, use identity fields derived from verified directory data where supported (C01), and require a documented, tightly scoped approval route for legitimate names that must be supplied separately. Disable CA-wide acceptance of requester-provided alternate-name attributes. Give dependent services narrowly governed templates with an approved method to supply legitimate names, then validate their normal uses (C06). A template snapshot leaves what the CA honors open.

For B2, scope issuance to a dedicated document-signing profile and its owners. Validate that intended signatures verify and that an unrelated trust decision rejects the profile. Treat Any Purpose and absent EKU as requiring documented constraints and relying-party evidence. Review B4 with the same control (C02). Retain required CA access to read the template when adjusting enrollment rights.

An enrollment agent acts on behalf of an eligible subject. Grant that role to named, reviewed agents, restrict the eligible subject population and templates at the CA, and require independent approval or authorized signatures where the workflow calls for them (C03). Reading a template, enrolling from it and administering its rules are three distinct business needs. Protect ownership and effective rights to change rules or permissions (C04).

**Exercise B.** Deputize one reviewer for B1/B6 and one for B3/B5. Each pair writes two control proposals, one per record, with an owner and one allowed and one denied result. Then jointly decide who should confirm B4's intended use before its next issuance and what disposition preserves evidence of previously issued certificates. A self-study learner can annotate both sets in turn.

For guidance on template lifecycle and least privilege, read [Microsoft Learn on managing certificate templates](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/manage-certificate-templates) and [Microsoft Learn on certificate posture controls](https://learn.microsoft.com/en-us/defender-for-identity/security-posture-assessments/certificates).
