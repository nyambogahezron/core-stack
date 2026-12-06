# Security Policy

## Reporting vulnerabilities

Do not open a public issue for a suspected vulnerability. Report it privately to the
repository maintainer through GitHub's private vulnerability reporting feature or a
documented private maintainer contact. Include impact, reproduction steps, affected
components, and any mitigations already considered.

## Credential management

- Never commit credentials, private keys, API secrets, database passwords, or tokens.
- Use `.env.example` files only for placeholder variable names and non-secret examples.
- Use local secret injection for development.
- Production secrets should use the deployment platform's secret manager.
- Rotate credentials on suspected exposure and document the affected systems.

## API security

- Authenticate application API calls with application-scoped credentials.
- Authorize every tenant and resource access.
- Apply short-lived credentials where practical and support key revocation and rotation.
- Validate request size, content type, pagination, and identifier formats.
- Return stable error envelopes without leaking stack traces or internal infrastructure details.
- Apply rate limits at the gateway and resource-specific limits where required.

## Data protection

- Define tenant ownership for every stored record.
- Encrypt transport traffic and use TLS for external services.
- Minimize stored personal and audit data.
- Use least-privilege database and object-storage roles.
- Document retention and deletion behavior before collecting data.
- Classify logs and exclude secrets and unnecessary personal information.

## Dependencies

Dependency updates must preserve license compliance and include a security-impact review
for production dependencies. Security findings should be addressed by the maintainer
before deployment.
