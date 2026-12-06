# Security Policy

## Supported Versions

The latest release on the default branch is supported with security fixes.

| Version | Supported |
| ------- | --------- |
| 0.x     | Yes       |

## Reporting a Vulnerability

Please do **not** open a public issue for a security vulnerability.

Report it privately through either channel:

- GitHub Security Advisories:
  <https://github.com/manuelgilm/tubectl/security/advisories/new>
- Email: manuelgilsitio@gmail.com

Include, when possible:

- a description of the issue and its impact
- steps to reproduce or a proof of concept
- the affected version or commit
- any suggested remediation

We aim to acknowledge reports within 48 hours and to provide a remediation
timeline after triage. Please give us a reasonable opportunity to fix the issue
before public disclosure.

## Scope

In scope:

- the CLI and single-tenant worker in this repository
- the YouTube, AI, and storage packages
- credential handling and token refresh
- the container image and deployment examples

Out of scope:

- the separately hosted multi-tenant service
- vulnerabilities in third-party services (YouTube, Azure, OpenAI, MLflow)
- issues that require a compromised host or already-leaked credentials

## Safe Harbor

We will not pursue legal action against researchers who:

- act in good faith
- avoid privacy violations, data destruction, and service disruption
- report findings privately and give us time to respond

Thank you for helping keep tubectl and its users safe.
