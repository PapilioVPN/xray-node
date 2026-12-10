# Check native configuration

Use the trusted standalone Xray v26.11.9 executable. Supply absolute file
paths and repeat `--config` to check the native merge in the supplied order.

```sh
xray-node check-config --xray /path/to/xray \
  --config /path/to/base.jsonc --config /path/to/override.yaml
```

It accepts native JSON, JSON with comments, YAML and TOML, up to 32 regular
files and 16 MiB of source file sizes at dispatch. The first file's directory
is the native working directory. Xray may read referenced resources and the
inputs must be operator-controlled. This is not a sandbox.

The command invokes one native `convert pb` per check, regardless of the file
count, and discards compiled output through `/dev/null`. It does not construct
or start an Xray runtime, open the configured listeners, or apply config to a
running instance. Success means acceptance by the native configuration builder,
not readiness or successful traffic. The native process has a ten-second
timeout and the CLI retains up to 16 KiB of combined diagnostics.

Use stdout for the success message and stderr for diagnostics. Exit 2 denotes
bad command usage. Exit 1 denotes validation, native execution or reporting
failure. The operation has no independent equivalent in PasarGuard Node v0.5.7.
Its Start combines config, lease and user operations, so their times are not
comparable as validation performance.

Run the suite against official Xray on Linux with
`XRAY_TEST_BINARY=/absolute/path/to/xray GOWORK=off go test -race ./...`.
