## Stop typing long commands

The file `~/.ssh/config` on your own machine gives each server a short name with all its settings:

```text
Host shop
    HostName shop.guild.test
    User ana
    IdentityFile ~/.ssh/id_ed25519
```

Now `ssh shop` does the same as `ssh -i ~/.ssh/id_ed25519 ana@shop.guild.test`. So do `scp notes.txt shop:` and every other program that uses SSH. Make the file with `nano ~/.ssh/config`. Lines that begin with `Host` start a new server.

To see what SSH will really do with a name, without connecting:

```console
$ ssh -G shop | head -n 3
host shop
user ana
hostname shop.guild.test
```

## Go through a gateway in one step

A server behind a gateway takes one more line, `ProxyJump`:

```text
Host stock
    HostName stock.guild.test
    User ana
    ProxyJump shop
```

`ssh stock` now connects to `shop` first and goes on to `stock` from there. Without the file, it is `ssh -J ana@shop.guild.test ana@stock.guild.test`.

```diagram
alt: One SSH connection carries the other, which is encrypted from end to end.
Your machine -> shop: outer connection
shop -> stock: carries the inner one
```

The gateway only passes on what it cannot read: the second connection is encrypted all the way from your machine to `stock`. Your private key stays at home, and the gateway sees neither your key nor your password. So this is better than signing in to the gateway and typing `ssh` there.

`ssh-copy-id stock` works the same way, through the gateway.
