# 0002. The gateway proxy bypasses the core

- Status: accepted
- Date: 2026-12-01

## Context
The gateway forwards every authenticated `/v1/*` request to rag-api unchanged. ADR 0001 routes business logic through `app`, but forwarding bytes has no business rule to hold there.

## Decision
The reverse proxy (`httputil.ReverseProxy`) lives in the inbound adapter `httpapi`, next to `/healthz`. Only authentication goes through the core. The proxy strips `X-API-Key`, propagates `X-Request-ID`, and limits only the wait for response headers (`ResponseHeaderTimeout`) so streams are not cut.

## Consequences
No use case, port or outbound adapter exists just to copy bytes, and streaming works without extra code. The decision stops holding once routing depends on a business rule (for example, picking an upstream by client plan or tenant): that choice must then move to a use case in `app`, behind a port.
