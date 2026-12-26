## The boarding queue is moving

Mina reaches the Windows desktop at the North Quay ticket kiosk. The relief clerk, Ivo, cannot. The ticket panel on Mina's screen still shows yesterday's sailings. A supervisor asks whether the kiosk can take the next customer. Which part of the kiosk would you need to see working before you could say yes?

In **Notebook**, use **Notes** for your evidence. Record your first kiosk decision so you can revisit it as new evidence arrives. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes for this page. The elective takes two 75-minute classes and 55 minutes of independent work. Bring basic knowledge of Windows desktops, network names and the difference between a user and a computer account. The first four North Quay Courses provide that background. Every exercise can be done independently with the evidence here. If working alone, write both sides of each paired exchange and compare the reasons.

## Three places to look

Active Directory Domain Services (AD DS) maintains domain accounts for people and computers. A domain controller (DC) holds the directory and provides domain authentication. A joined workstation stores and applies its own settings, including the policy for using cached sign-in information when it cannot contact a controller.

```diagram
alt: The clerk signs in at workstation ws. The workstation has a domain relationship with controller dc and separately requests operations from the fictional Ticket Desk service.
Ticket clerk -> Workstation ws: Windows sign-in
Workstation ws -> Controller dc: domain services
Workstation ws -> Ticket Desk: ticket requests
```

The first arrow is where a Windows session begins. The second covers services from the domain, including connected sign-in and authentication of the workstation itself. The third is where a specific ticket action succeeds or fails. Each has a different record and owner.

The pinned **MINILAB** topology in Dreadnode/DreadGOAD has the controller `dc.mini.lab` and the joined workstation `ws.mini.lab` in the single domain `mini.lab`. North Quay uses `ws` as the kiosk in a fictional overlay. The ferry operator, staff, settings, reports and Ticket Desk service are fictional. The diagram shows Ticket Desk as a service dependency in the story. The pinned lab has two hosts. [Pinned MINILAB topology data](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/MINILAB/data/config.json)

## Make an opening decision

Yesterday another terminal showed a saved sailing list during an outage. A service desk analyst asked the ticket application owner for the time of the last successful current sailing query. A list on screen proved that the panel could display saved data. A service record could establish whether it had fetched a current list.

Write two lines for today's call. In one, state the most you know from Mina reaching the desktop. In the other, name the outcome you would need from Ticket Desk before making a claim about current sailings. Keep both lines for the [incident packet](#read-packet).

All decisions in this Course use supplied exhibits. While the kiosk is on hold, staff route passengers to the staffed window under the approved continuity procedure. Start by [finding the workstation policy](#trace-policy).
