# Review guide

- Run the documented examples with the built binary and check their JSON.
- Check help, parameters, source names, relative assets, and the linked version
  through the normal command entry points.
- Confirm that terminal execution and encoding failures reach the CLI, and that
  cleanup failures remain visible alongside primary failures.
- Exercise Wire on loopback with the official client. Verify readiness,
  concurrent local and remote execution, and a debugger session.
- Confirm that output, session, plan, and Wire work settle before engine close,
  including during cancellation and serving errors.
- Run `make verify` and review the diff for lifecycle, documentation, and
  dependency pinning regressions.
