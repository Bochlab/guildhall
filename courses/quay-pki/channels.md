## Check how enrollment is protected

The terminal engineer says “the badge service is encrypted.” Which records would make that an operational assurance? Allow five minutes. An enrollment channel carries a request to an issuer. A web enrollment role and a remote procedure call (RPC) enrollment interface use different protections, even when requests end at the same CA.

### D. Enrollment assurance extracts

| Record | Harbor enrollment service at 14:20 |
| --- | --- |
| D1 | Staff web enrollment uses Hypertext Transfer Protocol Secure (HTTPS). Plain HTTP is still accepted for this enrollment role. Extended Protection for Authentication (EPA) is optional. |
| D2 | The Windows RPC enrollment interface accepts sessions without packet privacy. The older kiosk has a documented dependency and a replacement due next week. |
| D3 | A network certificate was issued to an approved workstation on Standby through its approved channel at 13:50. The clerk provided that receipt in answer to the request for Harbor channel evidence. |

For web enrollment, require HTTPS and EPA where the role uses Windows authentication, assess and restrict legacy NT LAN Manager (NTLM) use, and retire web enrollment roles without an approved use (C08). EPA helps bind Windows authentication to the service or protected connection. Document actual enforcement and dependencies for each approved web role, including any intermediary that terminates encryption. The visible padlock says the observed connection uses encryption. It leaves server-side EPA enforcement and other listener behavior open.

For RPC enrollment, require packet privacy so request and response data are protected with integrity and encryption at the interface (C11). Exact settings and supported clients are evidence questions. An older client belongs in a continuity decision with an owner, a time limit and an approved migration or alternate enrollment route. Use the endpoint-specific role and configuration evidence, supported-client outcome, and rejection receipt for a nonconforming case.

**Exercise D.** Write a two-row acceptance sheet. For each channel name the required protection, one approved-use result and one rejection result, and say where the reviewer should expect the decision to be recorded. Decide whether D3 is useful as an availability comparison and what is still needed to clear D1/D2. Use the [channel and issuer check](#channel-check) before going on.

Read [Microsoft Support on protecting AD CS web enrollment](https://support.microsoft.com/en-us/servicing/os/windows-server/2021/07/kb5005413-mitigating-ntlm-relay-attacks-on-active-directory-certificate-services-ad-cs) and [Microsoft Learn on RPC enrollment packet privacy](https://learn.microsoft.com/en-us/defender-for-identity/security-posture-assessments/certificates#enforce-encryption-for-rpc-certificate-enrollment-interface-esc11).
