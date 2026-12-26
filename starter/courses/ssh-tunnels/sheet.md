## Sign in

| To do this | Type |
| --- | --- |
| Make a key pair | `ssh-keygen -t ed25519` |
| Put the public key onto a server | `ssh-copy-id USER@SERVER` |
| Go through a gateway | `ssh -J USER@GATE USER@INNER` |
| Forget an old host key | `ssh-keygen -R SERVER` |
| See the settings for a name | `ssh -G NAME` |

## Settings in ~/.ssh/config

```text
Host gate
    HostName gate.example.com
    User ops
    ControlMaster auto
    ControlPath ~/.ssh/%r@%h-%p
    ControlPersist 30m

Host inner
    HostName inner.example.com
    User ops
    ProxyJump gate
```

## The shared connection

| To do this | Type |
| --- | --- |
| Is a master running? | `ssh -O check NAME` |
| End it and all its sessions | `ssh -O exit NAME` |
| Add a tunnel to it | `ssh -O forward -L 5000:127.0.0.1:80 NAME` |
| Take the tunnel away | `ssh -O cancel -L 5000:127.0.0.1:80 NAME` |

## Tunnels

| Kind | Type | Read it as |
| --- | --- | --- |
| Local | `ssh -fN -L 5000:127.0.0.1:80 NAME` | My port 5000 leads to port 80 of the server |
| Remote | `ssh -fN -R 7000:127.0.0.1:80 NAME` | Port 7000 of the server leads to my port 80 |
| Dynamic | `ssh -fN -D 1080 NAME` | My port 1080 is a SOCKS proxy through the server |

## Before you leave

- [ ] Did I close the tunnels I no longer need?
- [ ] Is my private key only on my own machine?
- [ ] Does my private key have a passphrase?
