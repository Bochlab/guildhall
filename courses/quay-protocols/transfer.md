## Carry the decision to another operator

Allow five minutes to read and 25 minutes to work with a partner. One person drafts the authorization decision and the other represents the service owner. Both write a prediction before speaking. Switch roles for the second packet. If working alone, write an objection that could change your first decision and evaluate it using only the exhibits.

## T1 at Alder Basin

| ID | Supplied record | Approved relationship |
| --- | --- | --- |
| T1a | At Alder Basin, Lines Interface reads the tug roster from the Spruce controller. The fleet team confirms validated TLS server name and identity, and the receiver reports successful SASL over TLS with valid channel binding. The current pilot DC policy requires LDAP signing and valid CBT. A supplied protected-bind fixture missing CBT received a refusal for that exact reason. An unsigned non-TLS SASL fixture also received a signing refusal. | Two clients are required for the Spruce pilot, Lines Interface and Night Allocation. Both must operate using SASL over TLS with valid CBT. |
| T1b | Night Allocation also uses SASL over TLS. Its supplied read stopped at the controller with the CBT requirement identified. Scope, permission boundary and all other release conditions for Spruce are confirmed in the handover. | Both jobs are needed to publish the staffed tug roster. The manual roster is approved while the pilot is held. |

Match the actors, intended path, required protection and decision to the North Quay evidence. Give the owner a one-sentence decision, the exact evidence for it and the positive and negative outcomes that would change it. Then exchange with your partner. They should be able to identify the same relationship even after you cover the names.

## T2 changes the service relationship

| ID | Supplied record | Approved relationship |
| --- | --- | --- |
| T2a | At Alder Basin, Lines Interface has the same evidence as T1a. Night Allocation formerly connected to Spruce. Its approved replacement obtains its roster from a local sealed export whose publisher is Lines Interface. The application owner supplied effective configuration and a completed end-to-end job on the validated export during the new pilot. A receipt documents the old direct connector's retirement and separate disposition of its prior CBT refusal. | Under the current approved design, Lines Interface is the only direct LDAP client for the Spruce pilot. Night Allocation must consume the sealed export successfully. |
| T2b | The same signing and missing-CBT refusal fixtures were recorded with Lines Interface's path, on the same Spruce build. Snapshot and outcome cover the pilot's receiving DC. All other release conditions are documented as met. | The roster still needs both jobs. The clients have different responsibilities in producing it. |

Decide again. Mark the one arrow you would redraw in T2. Name the current outcome now needed from Night Allocation, the protection that still applies on the live directory relationship, and what evidence you would require if retirement of the old connector were an unverified assertion. Changing a label leaves the control relationship intact. Changing the path changes which component can supply evidence about it.

Compare both decisions before revisiting [the desk sheet](#desk-sheet). In your [handoff](#write-handoff), include one sentence comparing the cases that would still make sense with the names replaced by roles.
