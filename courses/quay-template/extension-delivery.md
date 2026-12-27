## Three clocks and a missing alert

The booking clerk wants one more promise. If a practice dispatch notice goes missing, staff must know within two minutes. Allow five minutes to compare the supplied records. Use the same source and arrival distinction as in the event ledger.

Exchange handles mail. The ELK stack collects, indexes and displays searchable records using Elasticsearch, Logstash and Kibana. A Wazuh agent reports observations from a monitored host to a manager. A **heartbeat** is a periodic sign that a component can still communicate. It can continue while one particular stream of events is broken.

## Follow the same notice

All times are in UTC on the same day. The exercise clocks agree within one second. The notice ID links the first two records. The collector retains the original source and record number.

| Evidence | Time | Scope |
| --- | --- | --- |
| M1 · Exchange | 11:04:00 | Message tracking records internal recipient delivery for notice 81. The external delivery restriction has no test result. |
| E1 · ELK | 11:06:24 | The central index accepts the record for notice 81 with its original event time of 11:04:00. |
| Z1 · Wazuh | 11:06:25 | The endpoint agent sends a heartbeat. The last accepted training event was at 10:57. |
| Z2 · independent observer | 11:08:00 | A scheduled test event due at 11:05 is absent. No loss alert has reached the duty desk. |

The difference between M1 and E1 is 144 seconds. That is the delay before the central record was indexed. It cannot tell us when the recipient read the message. If an analyst used only the index at 11:06, they could miss a delivery that had already occurred.

## Decide what to hold

The duty desk requires an alert within 120 seconds of a missing scheduled event. For Z2, work out the deadline and compare it with the last observation. A later heartbeat cannot stand in for the missing test event. Ask what receipt would show that staff were actually warned.

Write a one-sentence release decision for each service. Name an observation that would reverse it. Keep the mail restriction, indexing delay and alert promise separate. When identifiers do not match, preserve both records and stop the comparison.

Try [the six acceptance decisions](#extension-decisions). For the field definitions, consult [Microsoft message tracking](https://learn.microsoft.com/en-us/exchange/mail-flow/transport-logs/message-tracking), [Elastic event fields](https://www.elastic.co/docs/reference/ecs/ecs-event) and [Wazuh agent management](https://documentation.wazuh.com/current/user-manual/agent/agent-management/index.html).
