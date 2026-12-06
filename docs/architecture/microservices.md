# Microservices Architecture

CallStack uses independently deployable Go modules. Microservices are separated by
business ownership rather than only by technical concern.

## Module rule

Every service and platform component:

- Has a dedicated Go module.
- Has a dedicated Dockerfile.
- Has configuration and documentation.
- Owns its schema or logical database namespace.
- Has independently runnable tests.
- Can start without compiling unrelated service source.

## Dependency rule

Synchronous dependencies should be explicit and limited. Asynchronous events are preferred
for workflows that do not require an immediate downstream result. Services must not share
database repositories or domain entities through packages.
