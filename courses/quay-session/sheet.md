## Keep beside the evidence

In **Notebook**, choose **Add this Sheet to notes** to keep the template with your evidence. Record what each exhibit actually establishes.

| If you have | It can establish |
| --- | --- |
| Authentication Service reply (AS-REP) | The controller issued a ticket-granting ticket (TGT) |
| Ticket-Granting Service reply (TGS-REP) | The controller issued a ticket for the service principal name (SPN) |
| Accepted application request (AP-REQ) | The service accepted the client’s Kerberos proof |
| Application reply (AP-REP) | The service proved its identity when mutual authentication was requested |
| Directory group entry | Current membership on the directory copy queried |
| Server-side access token | Security identifiers and attributes used for the access check |
| Share and file decisions | Whether the requested action passed each access check |

| Directory protection | What it covers |
| --- | --- |
| LDAP signing | Message integrity in an applicable SASL session |
| TLS or SASL sealing | Confidentiality and integrity in transit |
| Channel binding | Connection-specific authentication on applicable TLS and SASL binds |

## Check the same request twice

- [ ] Identify the caller, exact path, requested operation and time.
- [ ] Match the server and session to the authentication evidence.
- [ ] Compare the server-side group SIDs with each layer’s rules. Read inheritance at the exact file.
- [ ] Compare the directory change with the TGT and server session times.
- [ ] Predict a permitted action and a restricted action. Verify both in the intended context.
- [ ] Report observed results, remaining uncertainty and who can resolve it.
