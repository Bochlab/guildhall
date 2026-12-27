## The ramp board says released

At 06:26, the North Quay Ferries engineering desk gets a call about Ramp 4. The board shows **RELEASED** for job R4‑218. The duty engineer says the current inspection is still open. The next crew is due in at 06:35. What can you tell them before you know which record went wrong?

In **Notebook**, use **Notes** for your evidence. Record the event time, received time and what each exhibit can establish. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes. Bring basic Windows and networking knowledge and the ability to read a timestamped log. The earlier North Quay Courses provide background on identity and audit evidence. Everything needed for this case is supplied here. There are two 75-minute classes and 45 minutes of independent work. Work in a fixed secure classroom or from the same saved pages. You need paper or a text editor.

In the first class, make the 06:28 call using the evidence available then. In the second, revise it after the service owners respond and compare two cases from another terminal. Independently, write the handoff and sit the five-question quiz. Four correct answers pass the quiz.

## Find the owner of each decision

The pinned DRACARYS lab has one Active Directory forest and one domain, `dracarys.lab`. Balerion is its Windows domain controller, Vhagar its Windows member server, and Syrax its joined Linux server. These are inventory roles, verified against the [pinned DRACARYS data file](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/DRACARYS/data/config.json).

North Quay’s engineering office is a fictional overlay. In this case Vhagar hosts the inspection ledger. The duty engineer signs off there. Syrax packages job information for the crew’s board using a domain service account, an identity assigned to automation. Balerion handles domain authentication, the process of establishing an identity. The ledger’s approval is a business decision made by the engineer. The board publishes a copy for convenient reading.

```diagram
alt: The duty engineer records approval in the Vhagar ledger. Syrax makes a copy for the crew board. Balerion issues service tickets to the packaging identity.
Duty engineer -> Vhagar ledger: records approval
Vhagar ledger -> Syrax packager: supplies job data
Balerion -> Syrax packager: issues service tickets
Syrax packager -> Crew board: publishes summary
```

A service ticket may help Syrax reach Vhagar. The ticket provides no record of the engineer’s decision. If a discrepancy reaches a crew, the first operational question is which source the procedure allows them to rely on.

## Route a smaller call

Yesterday a fuel worksheet printed `READY`. The underlying signed issue register explained that only the paperwork was ready. The duty supervisor checked the register before the next handoff. Asking the print team what it rendered would help explain the discrepancy. The supervisor could answer the release question separately.

Write one question for the ramp duty engineer and one for the person who runs the board. Then [open the first evidence packet](#packet).
