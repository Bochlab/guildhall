## Close the support session

Allow five minutes. The duty manager wants to mark the support task complete when the analyst disconnects. Which receipt belongs on the handover?

```diagram
alt: Disconnecting the client leaves the remote desktop session running. Logoff or a policy that ends the session moves it from disconnected to ended.
Active session -> Disconnected session: client disconnects
Disconnected session -> Ended session: logoff or policy ends
```

A disconnected Remote Desktop Protocol (RDP) session can still have running programs and an existing security context. Configure appropriate idle and disconnected limits for administrative hosts, require named role-based remote access, and verify when the host actually finishes the session. Keep unsaved-work implications in the change plan. [Microsoft session limits](https://learn.microsoft.com/en-us/windows/client-management/mdm/policy-csp-admx-terminalserver)

Remote Credential Guard redirects Kerberos requests to the originating device and supports approved downstream access as the signed-in user. It requires Kerberos and a supported direct RDP connection. Restricted Admin keeps the user's credentials off the remote host and downstream access uses the remote computer's identity. Microsoft recommends Restricted Admin for helpdesk scenarios requiring administrative RDP to a potentially compromised host. Prefer a narrower approved management task where feasible. A helpdesk job that reads local service status should have a scope that ends at that target. A job needing access to another service as the user needs separate review. [Microsoft RDP credential protections](https://learn.microsoft.com/en-us/windows/access-protection/remote-credential-guard)

For E6, ask the remote administration owner for a fresh host-side session record tied to the operator and a completion or logoff receipt. Decide when to revisit the fallback decision while the gap is unresolved. Use E8 to add one continuity check and one denial check. Separately, a support pilot requires reading a network resource as the operator from inside the RDP session. Explain which credential protection might meet that need if its prerequisites hold and what the owner should verify.

Go to the [identity and session decision](#identity-check).
