<!-- SPDX-License-Identifier: MIT -->

# pi-sdk-go

pi-sdk-go is a fork of [PiG](https://github.com/Pi-in-Go/PiG) trimmed down to the Go SDK that swarm uses to run Pi sessions in-process. It keeps PiG’s original module path so existing imports and Go types stay compatible.

[Review upstream changes](https://github.com/detailyang/pi-sdk-go/compare/main...Pi-in-Go:PiG:main) to see commits on `Pi-in-Go/PiG` that this SDK’s `main` branch does not yet include.

## Use from Go

Keep the existing imports and set the replacement in the consuming module.

```go
replace github.com/Pi-in-Go/PiG => github.com/detailyang/pi-sdk-go v0.2.0
```

Call `cli.SetupEmbedding(cli.EmbedProcess{...})` once before starting sessions. Each `cli.EmbeddedSession` takes an absolute working directory, agent directory and its own environment. Pass streams to `cli.RunEmbeddedRPC` or a pseudo-terminal and resize channel to `cli.RunEmbeddedTerminal`. The caller owns the terminal. Both entry points run in the caller's process.

Use `EmbeddedSession.Crashed` for immediate notification and `cli.SessionCrash` to identify the returned error. `cli.InjectSessionFault` is for tests only. See [the embedding API](coding/cli/embed.go) and [session examples](coding/cli/embed_test.go).

For sessions without a user, `oppi.Extension(oppi.Options{})` from `coding/oppi` in `EmbeddedSession.Extensions` replaces the bash, read, edit and write tools and the system prompt with those of [Oppi](https://github.com/huggingface/oppi). See [D672](docs/additive-features.md#d672-oppis-tools-for-unattended-sessions) for what changes and its limits.

## Scope

The SDK keeps the TUI, inline extensions, the TypeScript and Node host, MCP, codemode, provider catalog and authentication, settings, skills, session storage and compaction. Node extensions still need a Node runtime. The nested Go extension module supplies types used by the host. The documentation bundle supplies the pages referenced by the system prompt. The JSON value codec in `durable/core/jv` preserves JavaScript serialization behavior.

This fork omits the standalone command, CLI distribution and update tools, Piglet builds, socket server, chord, durable execution and the native extension SDK staging bundles. It retains selected upstream parity fixtures, generation tools and session generators for the library. Standalone CLI, release, full upstream parity and removed extension SDK conformance suites are outside this fork.

## Attribution

Michael Kinsy created [PiG](https://github.com/Pi-in-Go/PiG) while working at Hewlett Packard Enterprise. PiG implements the behavior of [Pi](https://github.com/earendil-works/pi) in Go. See [LICENSE](LICENSE), [NOTICE](NOTICE) and [third-party notices](THIRD_PARTY_NOTICES.md).
