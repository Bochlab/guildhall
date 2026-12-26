## Forty computers, one list of people

With four computers, you can make each account by hand on each of them. With forty, nobody can. **Active Directory** keeps the people, groups and computers of a company in one place, and every Windows machine asks there. Most companies with Windows use it, so most administrators work with it each day.

In this Course you run a small domain, `guild.test`, for a week: a new colleague, a new team, a locked-out accountant and a rule for every screen.

## The words you need

| Word | Means |
| --- | --- |
| **Domain** | The people, groups and computers that are managed together. Ours is called `guild.test`, and `GUILD` for short |
| **Domain controller** | The server that keeps the directory and checks every sign-in |
| **Member** | A computer that joined the domain and trusts its controller |
| **Organizational unit** | A folder in the directory, OU for short |

```diagram
alt: You work on the member server. It asks the domain controller, which keeps the directory.
You -> Member server (admin): desktop
Member server (admin) -> Domain controller (dc): asks and changes
Domain controller (dc) -> Directory of guild.test: keeps
```

You work on a member server with the administration tools, and not on the domain controller itself. That is good practice: whoever controls that machine controls the whole company, so sign in there only when you must.

## Start your Range now

It takes 20 to 30 minutes to build, as Windows sets up a whole domain. Begin with it and read on meanwhile:

1. Open [A week in the domain](#a-week), a later unit of this Course.
2. Press **Launch**.
3. **Read on** brings you back here.

You should know your way around PowerShell and rights on a folder. **Windows basics for administrators** teaches both.
