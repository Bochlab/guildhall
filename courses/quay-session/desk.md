## The sailing list stays closed

At North Quay Ferries, the clerk at the relief desk needs the vehicle manifest before boarding the 06:10. Mina has signed in as usual. The file server recognizes her account, yet `\\castelblack.north.sevenkingdoms.local\Manifests\Current\0610.csv` stays closed. Her supervisor asks whether this is a sign-in problem or an access problem. Which record would let you answer?

In **Notebook**, use **Notes** for your evidence. Record your predictions so you can revise them as new exhibits arrive. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes for this page. Bring the ability to read a Windows file path and distinguish a domain controller, a domain account and a security group. Budget two study sessions of 45 and 55 minutes, including written practice and the Quiz.

All exhibits are fictional teaching records supplied in this Course. North Quay is a synthetic overlay on Game of Active Directory (GOAD), pinned at `74af01eb9916e524557b3e73f390cb670f403ea1`. Mina’s account is in `north.sevenkingdoms.local`. The controller for that domain is `winterfell`, and `castelblack` is the member computer that hosts the manifests.

## Three decisions for one request

```diagram
alt: The relief desk signs in with help from winterfell and later connects to castelblack, where share and file permissions determine whether Mina can read the manifest.
Relief desk -> winterfell: domain sign-in
Relief desk -> castelblack: file service sign-in
castelblack -> Manifest: access decision
```

A domain sign-in establishes Mina’s Windows session on the desk. A network connection can establish a separate authenticated session at the file service. **Authentication** establishes which identity is making the request. **Authorization** determines what that identity can do in its current session. Signing in to the desk gives Mina a place to work. The manifest stays under the control of the server that holds it.

| Provided record | What happened | What this establishes |
| --- | --- | --- |
| Relief desk sign-in | Mina’s domain sign-in succeeded | The desk established a session for Mina |
| File service session | The server accepted Mina’s network authentication | The file service established Mina’s identity |
| File operation | The server refused Mina’s request to read the 06:10 manifest | File access failed after authentication |

A generic message like “Access denied” can appear at several points. In this example the supplied file service record places the denial after network authentication. Ask which group identities the file server saw and which permissions it evaluated.

In your notes, label each supplied record as desk sign-in, network authentication or authorization. Now imagine the only records you have are a successful desk sign-in and “Network path not found” at the desk. Write the earliest unconfirmed step and name one record that would let you tell whether the file service was reached. Take that distinction into [Trace the tickets](#tickets).

Read Microsoft’s account-to-access overview and find where a process’s access request is checked. [Security principals](https://learn.microsoft.com/en-us/windows/security/identity-protection/access-control/security-principals)
