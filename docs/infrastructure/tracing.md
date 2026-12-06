# Distributed Tracing

OpenTelemetry is the tracing baseline. Services should propagate trace context across
HTTP and RabbitMQ boundaries and export traces through an OTLP collector in later
implementations.
