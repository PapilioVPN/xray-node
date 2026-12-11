# Contributing to Xray Node

Own management of Xray Core as an independent project. The main Node is not a runtime dependency. Application clients use a documented contract rather than importing daemon implementation.

Before proposing an operation, show the caller, one owner, the inputs and
observable result, and the native operation it uses. Keep Go code in small
ordinary packages and keep tests beside the code they verify. A completed
change should explain how to reproduce its behavior.

Build with `go build ./cmd/xray-node`. See [verification](docs/verification.md)
for race tests and the independent Bridge fixture.
