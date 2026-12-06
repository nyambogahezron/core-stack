# Contributing

CallStack is a learning-oriented monorepo. Contributions should improve one clear boundary
and preserve the separation between domain, application, transport, infrastructure, and workers.

## Workflow

1. Start from `main`.
2. Create a topic branch.
3. Add or update focused documentation and tests.
4. Run the smallest relevant validation.
5. Open a pull request and request review.

### Branch names

- `feature/issue-123-short-description`
- `fix/issue-123-short-description`
- `refactor/issue-123-short-description`
- `docs/issue-123-short-description`
- `chore/issue-123-short-description`

When no issue exists, omit the issue number but keep a short, descriptive suffix.

## Commit messages

Use Conventional Commits:

```text
feat(email): add template retrieval contract
fix(sms): validate provider response
docs: document RabbitMQ topology
test(webhook): add signing integration tests
chore: update development dependencies
```

Keep the subject imperative, lower-case, and below 72 characters. Use a body to explain
intent and tradeoffs when the change is not obvious.

## Pull requests

- Link the GitHub Issue being addressed.
- Summarize behavior and architectural impact.
- List validation performed.
- Include API, migration, and configuration changes in separate reviewable commits where practical.
- Do not include secrets, generated credentials, or unrelated reformatting.

## Code review

Reviewers should verify:

- Service ownership and module boundaries remain intact.
- Domain code does not depend on infrastructure implementations.
- API and configuration conventions are followed.
- Tests cover behavior and failure cases.
- Documentation matches the implemented behavior.

## Definition of Done

A change is complete when tests pass, relevant documentation is updated, configuration
is safe for all environments, migrations are reversible or migration safety is documented,
and a reviewer can understand the change without relying on the original discussion.
