## The 06:10 is waiting

At North Quay Ferries, dispatch checks a list of vehicles before the ramp lifts. Today Mina can sign in at the relief desk, but she cannot open the manifest. Her colleague suggests creating a second account. Would that help?

In **Notebook**, use **Notes** for your evidence. For each decision, record what you predict, the record that could test it and what you would say if that record were missing. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes. Bring your knowledge of Windows files and network names. By the end, you should be able to direct three questions to the people who can answer them.

## Where would you look?

Windows Server can do several jobs. **Active Directory Domain Services** (AD DS) keeps records of users, computers and groups. A server that holds a copy of that directory and provides sign-in services is a **domain controller**. The file server has another job. It stores the manifest and decides whether a request to read it should succeed.

```diagram
alt: The desk uses a controller for domain sign-in and asks a separate file server for the manifest. The controller does not serve the file.
Relief desk -> Controller: domain sign-in
Relief desk -> File server: read request
```

These arrows show responsibilities. A computer may also let a returning user sign in with cached information while a controller is unreachable.

| Record | Where it lives | What it can tell us |
| --- | --- | --- |
| Mina’s user account | Directory | Which identity she uses |
| Relief desk computer account | Directory | Which machine joined the domain |
| Sailing manifest | File server | What dispatch saved |

## Try a smaller question

The file server recorded a request from Mina and refused to read the document. That places the request at the server. Ask which account the server recognized and which permission it evaluated. A new account would add a second identity before we have explained the first.

> [!TIP]
> Record the time, computer, requested action and exact message. “Access denied” and “Network path not found” send you to different people.

Now suppose Mina can read the file, but the last two vehicles are missing. Write the name of the record you would check and one thing a successful sign-in cannot establish. Then [route a second call](#dispatch).

Read [How Microsoft organizes the directory](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/understanding-the-active-directory-logical-model).

Use the [study guide](#route) to choose a pace that suits you.
