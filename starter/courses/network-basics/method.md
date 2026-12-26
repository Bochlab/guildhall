## From the bottom up

You now know a question for each layer. Ask them in this order, and stop at the first one that gets a bad answer: that is where the fault is.

```diagram
alt: Five questions in order. The first bad answer shows where the fault is.
Own address (ip address) -> Way there (ping)
Way there (ping) -> Name (dig, getent)
Name (dig, getent) -> Program (ss)
Program (ss) -> Firewall (ufw)
```

1. **Do I have an address and a gateway?** `ip address`, `ip route`
2. **Does the other machine answer?** `ping` its address
3. **Does the name lead to that address?** `dig +short`, and `getent hosts` on the machine that has the problem
4. **Does a program listen, at an address others can reach?** `sudo ss -tlnp` on the server
5. **Does a firewall let it through?** `sudo ufw status` on the server

## An example

Kim cannot open `http://news.guild.test:8080/`, and Ana can.

- Kim's machine has an address and a gateway. Good.
- `ping 10.7.10.40`, the address of the news server, answers. Good.
- `getent hosts news.guild.test` on Kim's machine says `10.7.10.14`. Here it is: a wrong address.

There is no need to look at the firewall. Ana's visit already showed that the site and its firewall work. **Who else has the problem?** is the cheapest question of all.

> [!TIP]
> Ask from the machine that has the problem. A test from your own desk can work and prove nothing about Kim's.

Change one thing at a time, and test after each. If it did not help, take it back. Otherwise you end up with four changes and do not know which one mattered.
