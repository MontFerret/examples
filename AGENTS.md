# Ferret Examples contributor guide

This Go application is an educational reference for FQL and embedding Ferret v2.
Use published Native Ferret, Unified API, Wire, and Contrib APIs. Keep runtime
composition in `internal/runtime`, command handling in `internal/cli`, and the
FQL examples independent of Go registration.

Use lowercase FQL keywords and function names in examples, tests, and docs.
Keep examples deterministic and self-contained. Place relative assets beside
the entry script or below its directory. Include an invocation and required
parameters in the README. Explain host services and lifetime decisions in the
embedding guide.

Keep machine-readable result output on stdout and diagnostics, logs, and
listener status on stderr. Wrap the same Native engine when Wire is enabled.
Settle all runtime work and Wire cleanup before closing that engine.

Run `make verify` and use [REVIEW.md](REVIEW.md) before delivery. Preserve the
repository license.
