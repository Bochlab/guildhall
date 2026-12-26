## Keep uploads and application code apart

Allow six minutes. The intake owner wants uploads reopened before the rush. Which changes would retain the receipt workflow and keep a service account within its assigned job?

Windows App Control for Business evaluates whether covered code can run under the effective policy. Audit mode records what policy would have blocked while allowing it to continue. Use a representative canary to tune policy with approved software, then verify enforcement and code-integrity telemetry on each target. The Antimalware Scan Interface (AMSI) lets integrated applications request content scanning, including supported script and memory streams. Behavior monitoring observes runtime activity such as process, file and service changes. Ask separately which applications call the interface and whether telemetry is fresh. These layers matter even when work leaves little on-disk evidence. [Microsoft App Control rules](https://learn.microsoft.com/en-us/windows/security/threat-protection/windows-defender-application-control/select-types-of-rules-to-create) · [Microsoft AMSI](https://learn.microsoft.com/en-us/windows/win32/amsi/antimalware-scan-interface-portal) · [Defender behavior monitoring](https://learn.microsoft.com/en-us/defender-endpoint/behavior-monitor)

```diagram
alt: Intake writes schedule data to a separate non-executable store. Only the release identity can modify published application code.
Intake identity -> Schedule store: write data
Release identity -> Published application: deploy code
```

Internet Information Services (IIS) request filtering limits accepted requests. The application must also validate uploads as expected schedule data. Keep uploads outside the published application, deny execution there, prevent code writes by the worker identity and review deployment permissions. Ask for the accepted schedule receipt and an ordinary rejected unsupported-format receipt from the canary. Confirm storage permissions and publication policy independently. [Microsoft IIS request filtering](https://learn.microsoft.com/en-us/iis/manage/configuring-security/configure-request-filtering-in-iis)

An access token carries identity, group identifiers and privileges. A service may legitimately impersonate a caller to perform an access check using that caller’s token. The Windows “Impersonate a client after authentication” right belongs only with documented service needs. Review effective assignment and service configuration permissions with the owner. Routine support should use a named low-privilege identity. User Account Control (UAC) governs how an administrator elevates. Require approval and constrain membership and service changes separately. [Microsoft impersonation policy](https://learn.microsoft.com/en-us/windows/security/threat-protection/security-policy-settings/impersonate-a-client-after-authentication) · [Microsoft UAC](https://learn.microsoft.com/en-us/windows/security/application-security/application-control/user-account-control/how-it-works)

For E4, name one permitted support operation, one configuration operation that should be denied and the evidence that would verify both. Independently decide whether E2 and E3 justify fleet-wide release. Give an owner and scope for the missing evidence. Then [review the endpoint decision](#endpoint-check).
