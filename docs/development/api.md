# API Design Conventions

## Resources and versions

- Use plural resource names and `/v1/` for the initial API version.
- Use nouns for resources and standard HTTP verbs.
- Keep routes shallow and avoid action names unless an operation has no resource mapping.

## Responses

- Return JSON.
- Use `201` for creation, `202` for accepted asynchronous work, `204` for no content,
  `400` for invalid input, `401` for missing authentication, `403` for authorization failure,
  `404` for missing resources, `409` for conflicts, and `429` for throttling.
- Validate and document pagination, filtering, idempotency, and cursor semantics.
- Avoid returning implementation stack traces or credentials.
