# Security policy

## Supported versions

Security fixes are made for the latest release only.

| Version        | Supported |
| -------------- | --------- |
| Latest release | ✅        |
| Older releases | ❌        |

## Reporting a vulnerability

Please do not open a public issue for a security problem.

Use GitHub's private vulnerability reporting instead: **Security → Report a vulnerability**
on this repository. The report is visible to the maintainers only, and you can follow its
status and exchange messages there.

Report anything that could put users at risk, for example:

- credentials or session tokens ending up in logs, error messages or generated files,
- unintended modifications or deletions through crafted input (keys, patterns, queries),
- the npm launcher accepting a payload that does not match its checksum,
- a way to inject into the release pipeline.

Include the affected version, the service and endpoint you were connected to, and the steps to
reproduce. Please remove real credentials from anything you attach.

## Scope of this policy

LocalDevTool is a client. It connects only to the endpoints you configure, and it exposes a
network service only when started in a debugging mode: with `AWSTOOL_HTTP_ADDR` set, or built
with `wails3 task build:server`. Do not run those modes on an untrusted network, because anyone
who can reach the port can use the configured connections. Vulnerabilities in AWS, LocalStack,
MinIO, Redis or in the operating system belong to their respective projects.
