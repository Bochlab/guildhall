North Quay Ferries is reopening its self-service ticket desk after an overnight maintenance window. The shift lead asks you to verify which kiosk Windows is running on, whether the kiosk can currently use its machine relationship with the domain, and which local entry records its latest startup. You have about five minutes to review the method before answering the practice questions.

In **Notebook**, use **Notes** for your evidence. Record your predictions about the kiosk and the evidence you would use to test them. Choose **Add to report** to copy all notes into your private **Report**. Your Range work is graded through the Course.

## Give each claim its own source

Read the computer name, domain and join status from local Windows system information. Then run a separate **secure-channel test**. The secure channel is the workstation's authenticated connection to its domain. A successful test confirms that relationship at the time of the test.

A joined machine can lose contact with its controller. A failed test calls for investigation of availability and time, even if the join still looks correct. Leave any repair to the service owner.

Read startup evidence in the Workstation's **System** log. Event ID identifies a type of event. A **record number** identifies one entry within that particular log. Carry along the computer, channel, provider, Event ID and event creation time in UTC so the entry can be located and checked again.

```diagram
alt: Compare three sources for the kiosk. Local system information records the name and domain join. The secure-channel test checks the current relationship. The System log supplies the startup event reference.
Local system information -> Kiosk reference: Name and domain join
Secure-channel test -> Kiosk reference: Current machine result
System log -> Kiosk reference: Startup entry locator
```

## Work one example

Suppose the training kiosk named `ticket-demo` reports `ferry.example` and `PartOfDomain = True`. Its channel test also returns `True`. The two results support separate findings. Windows is configured to belong to the expected domain, and the workstation could use its computer relationship when checked.

The newest local System record from `Microsoft-Windows-Kernel-General` with Event ID 12 is record `731`, created at `2026-09-17T08:42:10.1234567Z`. Another entry labeled record `713` has the same event type and minute. Use record `731` and its full timestamp for the reference. The System log is where you corroborate the reference.

These values are fictional. In the [Range Unit](#verify-kiosk), use the values returned by your own assigned Workstation. Your CSV keeps only the fields needed for the reference.

## Pause before reopening

The terminal reports the expected join and a recent startup. The secure-channel test times out. Can you sign off on the kiosk?

Keep the desk on hold. The startup record can place the reboot in the maintenance window. The join record tells you how Windows is configured. Neither establishes current communication with the domain. Record the timeout separately and ask the service owner to check readiness before you repeat the test.
