## Specify what would justify reopening

The network desk expects to clear the uplink fault. Lian has a short maintenance window and one closed kiosk. What would you ask each owner to check before the shift lead puts it back into use?

Keep the test on the same workstation, with the authorized test operator, the expected role and a recorded window. A **control** is a deliberate comparison that helps distinguish causes. Starting a fresh Windows session avoids confusing an old desktop with a new sign-in. A fresh training fixture marker avoids confusing a saved list with the app's current response. The test observes a protected training action that must stay blocked as well as an ordinary action that must work.

```diagram
alt: Check the connected workstation and compare effective policy with the approved rule. Test the expected rejection offline. Reconnect, repeat the service checks and report all results to the shift lead.
Connected workstation -> Effective policy: compare approved rule
Effective policy -> Offline behavior: check expected rejection
Offline behavior -> Connected service: restore and retest
Connected service -> Shift lead: report gate results
```

The diagram is the order North Quay uses for final verification after any necessary corrective work. Connected workstation health includes reachability and the member-computer channel. The disconnected test is a planned comparison at the closed kiosk. The final connected check re-establishes a fresh domain session and service behavior after the offline check.

## Write acceptance criteria before the returns arrive

| Question | Evidence to request from the owner |
| --- | --- |
| Can the workstation use the domain? | Network desk confirms the kiosk can locate and reach its expected controller. Endpoint and directory staff confirm the channel on the joined computer, then compare a fresh Windows domain session with the matching controller record. |
| Is the device policy effective? | Endpoint and directory staff check the current OU and a fresh computer-scope result. They compare the winning policy and cache value with the approved baseline. |
| Does the offline restriction hold? | An authorized verifier uses the same returning test clerk who previously signed in from cache. During the planned offline phase, request one fresh domain sign-in on the closed kiosk. The expected outcome is a refusal with no desktop. Record the isolation evidence and restore the normal connection. |
| Does the clerk role work after reconnection? | The ticket service owner confirms a current training read returns that test window's fixture marker. In the same clerk context, a supervisor-only test action must be denied with no change to the training record. |

The fixture is a synthetic sailing and revision marker in the service owner's test area. The supervisor-only operation is an authorization check there. The packet supplies the owner's returns as evidence. No test needs changes to a passenger record or to clerk access.

### Decide when to stop

On a training terminal, suppose the intended restriction is proven but the reconnected ticket panel again shows an old list. Stop before reopening. The dated panel still needs a current service response for the same operator and fixture. Ask the service owner to establish the cause while the shift lead continues the staffed fallback.

Before [opening the verification returns](#read-returns), list the owner and expected observation for each question. Underline one observation that would send the decision back to the staffed window. Explain why a first-time user is a poor control for proving that previously available offline sign-in is now blocked.
