# Run your first CTF

**Sort the inbox** is a CTF for beginners that comes with Guildhall. Each person gets a Kali desktop, finds three lost files, puts copies of them in order and packs the result. It needs no lesson before it. This page takes it from the starter content to a Scoreboard.

## What it needs

| | For each person |
| --- | --- |
| Memory | 6 GB: 4 for the desktop, 2 for the router Ludus adds |
| Processors | 6 virtual ones, busy only while the desktop starts |
| Time to deploy | about 6 minutes, more when several start at once |
| Time to play | about 45 minutes |
| On Ludus | the template `kali-x64-desktop-template`, built |

So a class of 10 needs 60 GB of the **Server Budget**. With less, launches wait in the Launch Queue and start as others end. Ask people to launch before the lesson begins.

## Publish it

An Author or an Admin does this once.

1. In an empty Forge, press **Add starter content**. In a Forge that has projects, pack the two folders in a checkout and upload the archive under **Forge > Projects**: `tar czf ctf.tar.gz -C starter blueprints/kali-desktop ansible courses/sort-the-inbox`.
2. Open **Kali desktop** and make a release of it. It brings a role for the Ludus server, so an Admin approves it.
3. Open **Sort the inbox** and do the same. Its Test run shows that every Check works on your server.

It is published now, and Private: nobody finds it until you assign it or an Admin makes it Public.

## Give it to a Class

An Instructor does this.

1. In **Teach > Assignments > Courses**, open **Sort the inbox** and turn on **Scoreboard**.
2. In **Teach > Assignments**, press **New Assignment**, choose **Sort the inbox** and your Class, and set the days if it should open and close.

The CTF is now in **Arena** for those people, and on their Home.

A CTF can also be a step of a Campaign, in order with Courses. It has no Scoreboard there.

## While they play

- People launch the Range, open the desktop in the browser and press **Submit** as often as they like. Each Submit shows which Checks passed, and those that did not pass offer their hints, one at a time. Hints cost no points.
- 70 of 100 points pass. The Scoreboard counts all of them, from each person's best Submit. Who got there first wins a tie.
- Only the people of the Assignment and staff see its Scoreboard. It is on the CTF's page.
- Open the Assignment to see who has started, passed or is stuck. **People and evidence** shows each Submit, Check by Check.

A Range ends by itself after the Range Lifetime, if an Admin set one. Ask people to press **Destroy** when they are done, so that the memory is free for the next.

## Open it to everyone

An Admin turns on **Public** on the CTF's page in Teach or the Forge's Library. It is then in everybody's Arena. The Scoreboard stays with the Assignment: who plays it on their own gets the points and the XP, and no place on that board.

To make a CTF of your own from it, see [Write content](authoring.md).
