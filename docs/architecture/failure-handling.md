# Failure Handling

Distributed failures must be visible and recoverable.

## Requirements

- Set client and downstream timeouts.
- Define retry budgets and retryable status or error types.
- Use exponential backoff with jitter for repeated work.
- Make message consumers idempotent.
- Record failed deliveries and expose failure inspection.
- Preserve message data until the delivery policy completes.
- Distinguish transient dependency failure from permanent invalid input.
- Add health and readiness endpoints only after they measure real dependencies.

```mermaid
flowchart TD
    A[Operation] --> B{Failure?}
    B -- No --> C[Commit / acknowledge]
    B -- Yes --> D{Retryable?}
    D -- Yes --> E[Retry with backoff]
    D -- No --> F[Dead-letter or durable failure record]
```
