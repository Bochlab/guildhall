## The first sailing needs a decision

Mina can read a training manifest at the relief desk. The overnight change report says “connection successful.” In 40 minutes the freight desk needs its booking feed, and the harbour office needs a directory-backed badge lookup. The duty manager asks whether all three services are ready. Which of those decisions would you sign with the evidence in front of you?

In **Notebook**, use **Notes** for your evidence. Record each role’s prediction before you compare the results. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes for this page. The elective takes two 75-minute classes and 55 minutes of independent work. Bring basic knowledge of Windows networking, Active Directory Domain Services (AD DS), group permissions and Kerberos. The first four North Quay Courses supply that background.

## The setting and the case

The GOAD host and domain names here come from Dreadnode's pinned lab inventory. Kingslanding belongs to `sevenkingdoms.local`, Winterfell and Castelblack to `north.sevenkingdoms.local`, and Meereen and Braavos to `essos.local`. Kingslanding, Winterfell and Meereen are domain controllers (DCs). Castelblack and Braavos are member servers. The inventory is a map for the exercise. [GOAD topology data at commit b677168](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/GOAD/data/config.json)

North Quay Ferries is a synthetic overlay. The services, users, business boundaries, network segments, operating system builds, and all evidence and outcomes in this Course were invented for the case. Here, dispatch reads manifests on Castelblack, the freight scheduler exchanges approved booking records with Braavos, and the badge application reads selected directory data from Winterfell.

```diagram
alt: In the fictional service overlay Castelblack serves the manifest to dispatch and Winterfell supplies directory data to the badge application. Braavos serves the freight scheduler separately.
Dispatch desk -> Castelblack: manifest read
Badge app -> Winterfell: directory read
Braavos (Freight service)
```

The arrows show two approved service relationships. Braavos has its own owner and an independent release decision.

## What your signature means

For each workflow you will state which relationship was checked, whether the intended control took effect, whether the approved task still worked and whether the supplied evidence leaves an unresolved gate. A **gate** is a condition the duty manager has agreed must be met before opening the workflow.

Write the most precise claim Mina's report supports. Then write one more record you would request before deciding if dispatch can reopen. Keep both lines for [the case file](#read-packet).
