# Security Policy

## Reporting a vulnerability

Please do not report security vulnerabilities through public GitHub issues.

Report them privately through GitHub's
[private vulnerability reporting](https://github.com/Zu-rin/dns-recordset-api/security/advisories/new).
Include the affected component (API, XFRer, migrate), the steps to reproduce, and the impact.

## Scope

Authentication by the `X-Tenant-ID` header is a placeholder and trusts the client.
Do not expose the API to untrusted networks until it is replaced with real authentication.
This is a known limitation, not a vulnerability.
