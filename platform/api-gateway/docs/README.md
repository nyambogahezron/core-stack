# API Gateway Architecture

Route external `/v1/` traffic to platform and service APIs. Keep business logic out of
the gateway. It may authenticate API keys, resolve application/tenant scope, apply
rate limits, and add correlation metadata.
