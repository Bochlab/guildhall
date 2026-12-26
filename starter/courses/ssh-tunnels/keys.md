## "The authenticity of host can't be established"

Everybody has seen this question, and nearly everybody types `yes` without reading it. What does SSH want to know?

```console
$ ssh ops@gate.guild.test
The authenticity of host 'gate.guild.test (10.7.30.10)' can't be established.
ED25519 key fingerprint is SHA256:3uYw0Zt5m1qkXo8sV2bLr7HnQeJf6TgCd9PaKi4RxEs.
Are you sure you want to continue connecting (yes/no/[fingerprint])?
```

Each server has a **host key**, by which you know it again. SSH shows its **fingerprint** the first time, because it cannot know whether this is the real server. Compare it with what the server's administrator gives you, then type `yes`. SSH keeps the key in `~/.ssh/known_hosts` and does not ask again.

> [!WARNING]
> If SSH later says `REMOTE HOST IDENTIFICATION HAS CHANGED`, stop. Either the server was installed anew, or somebody stands between you and it. Ask before you go on. If it was installed anew, `ssh-keygen -R gate.guild.test` removes the old key.

## A key instead of a password

A password can be guessed, and it is the same for whoever learns it. With a **key pair**, you prove who you are without sending a secret:

- The **private key** stays on your machine, and nobody else gets it.
- The **public key** goes onto each server you want to reach. It is no secret.

Make a pair:

```console
$ ssh-keygen -t ed25519
```

Press Enter to accept the file, `~/.ssh/id_ed25519`. Then it asks for a **passphrase**, which protects the private key if somebody steals the file. On a real machine, give it one. In this exercise you can leave it empty.

Put the public key onto the server. This asks for the password one last time:

```console
$ ssh-copy-id ops@gate.guild.test
$ ssh ops@gate.guild.test
```

`ssh-copy-id` adds your public key as one line to `~/.ssh/authorized_keys` on the server. Whoever is listed there may sign in. To take the right away again, delete the line.

## Type the passphrase once

`ssh-agent` keeps your unlocked key in memory, so you type the passphrase once a day:

```console
$ eval "$(ssh-agent)"
$ ssh-add
```

A desktop usually starts the agent for you.

> [!CAUTION]
> `ssh -A` lends your agent to the server you sign in to. An administrator of that server can use your key for as long as you are there. The next lesson shows a way that needs no such trust.
