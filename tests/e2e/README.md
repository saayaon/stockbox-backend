# End-to-end tests

Tests that drive a deployed API over the network (its own base URL, its own database)
belong here, behind the `e2e` build tag:

```go
//go:build e2e
```

Tests that wire the application in-process and talk to a disposable PostgreSQL database
live in `tests/integration` instead; run them with `make test-integration`.
