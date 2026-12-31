# Run your first CTF

**Sort the inbox** is a CTF for beginners that comes with Guildhall. Each person gets a Kali desktop, finds three lost files, puts copies of them in order and packs the result. It needs no lesson before it. This page takes it from one button to a Scoreboard.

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

An Admin does this once.

1. Open **Forge > Courses > Ready-made**. It needs [Ludus connected](ludus.md) and the template built. If the template is not built yet, press **Build now**, which takes about an hour.
2. Press **Publish**. The page names the code this puts on the Ludus server: a role that lets the browser reach the desktop.

It is now in everybody's **Arena**. To keep it for a Class only, turn off **Public** under **Forge > Courses > All versions**.

## Run a Simulation

For a group that starts together, an Author can save the CTF Range Unit as a reusable **Scenario** in **Forge > Scenarios**. Give participants a short briefing without answers.

1. In **Teach > Simulations**, choose **New Simulation**. Set the Scenario, the local start time and who can run it in **Details**. In **People**, choose accounts or filter by Class and choose **Add all shown**. Check names, time zone, machines and RAM in **Review**. **Schedule Simulation** sends invitations without starting Ranges.
2. Before release, **Reschedule** updates the existing calendar entry. Prepared Ranges keep their original lifetimes. **Cancel Simulation** withdraws the invitation and removes prepared Ranges. Check **Needs attention** until removal is confirmed.
3. Each participant sees the invitation on Learn Home. Choose **Prepare Ranges**, then **Release Simulation** when everyone is ready. The scheduled time is a reminder. An existing VPN or Ludus connection may already reach prepared machines. Simulations are untimed. Guildhall cannot guarantee isolation before release or equal working time.
4. From Teach Home, open the roster to follow each participant’s progress. **View Range** shows the machines, power and addresses. For a failed deployment, check the step, clear that Range and choose **Replace Range** for that participant. Other participants keep working. **Add participants** lets somebody in who comes late, and **More** on a card suspends or removes one.
5. Participants choose **Join Simulation** in Learn when their machines are ready. **End Simulation** closes access and removes the Ranges. Save any work you need first. Graded attempts remain recorded.

## Give it to a Class

An Instructor does this.

1. In **Teach > Courses**, open **Sort the inbox** and turn on **Scoreboard**.
2. Open your Class in **Teach > Classes** and choose **Assign > Course or Range design**. Pick **Sort the inbox**, check the selected Class and set any dates. Choose **Assign**.

The CTF is now in **Arena** for those people, and on their Home.

A CTF can also be a step of a Campaign, in order with Courses. It has no Scoreboard there.

## While they play

- People launch the Range, open the desktop in the browser and press **Submit** as often as they like. Each Submit shows which Checks passed, and those that did not pass offer their hints, one at a time. Hints cost no points.
- 70 of 100 points pass. The Scoreboard counts all of them, from each person's best Submit. Who got there first wins a tie.
- Only the people of the Assignment and staff see its Scoreboard. It is on the CTF's page.
- Open the Assignment to see who has started, passed or is stuck. **People and evidence** shows each Submit, Check by Check.

A Range ends by itself after the Range Lifetime, if an Admin set one. Ask people to press **Destroy** when they are done, so that the memory is free for the next.

## Open it to everyone

While it is **Public**, it is in everybody's Arena. The Scoreboard stays with the Assignment: who plays it on their own gets the points and the XP, and no place on that board.

To make a CTF of your own from it, see [Write content](authoring.md).
