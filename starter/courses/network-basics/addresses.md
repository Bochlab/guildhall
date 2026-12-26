## Is the other machine a neighbour, or far away?

Before a machine sends anything, it decides one thing: is the other address in my own network? If so, it sends straight to it. If not, it hands the packet to its **gateway**, the router that knows the way.

## Read your own address

```console
$ ip address show eth0
2: eth0: <BROADCAST,MULTICAST,UP,LOWER_UP> mtu 1500 state UP
    inet 10.7.20.15/24 brd 10.7.20.255 scope global eth0
```

`10.7.20.15` is the address. The `/24` says how much of it names the network: here the first three of the four numbers. So this machine's network is `10.7.20.x`, and everything else is far away.

| Address | Seen from 10.7.20.15/24 |
| --- | --- |
| `10.7.20.99` | A neighbour: sent straight to it |
| `10.7.10.10` | Another network: sent to the gateway |
| `127.0.0.1` | This machine itself. The name for it is `localhost` |

`UP` and `LOWER_UP` say that the card is on and has a link. Without an `inet` line, the machine has no address, and nothing further can work.

## Read the way out

```console
$ ip route
default via 10.7.20.254 dev eth0
10.7.20.0/24 dev eth0 proto kernel scope link src 10.7.20.15
```

The line `default` names the gateway: all that has no better line goes to `10.7.20.254`.

## Ask whether somebody answers

```console
$ ping -c 3 10.7.10.10
64 bytes from 10.7.10.10: icmp_seq=1 ttl=63 time=0.71 ms
```

`ping` sends a small question and waits for the answer. `-c 3` stops after three. An answer proves that the way there **and** back works.

> [!NOTE]
> No answer proves less than you think. Many machines are set not to answer a ping while their services work well. Then ask the service itself.

`traceroute 10.7.10.10` lists each router on the way. It shows how far a packet gets.
