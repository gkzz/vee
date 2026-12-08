# vee

**Know before you upgrade.**

vee (Version Evidence Explorer) is a local CLI for reviewing staged Go dependency updates. It compares module requirements in HEAD and the Git index. The built-in policy blocks newly reported advisories and incomplete required comparisons. A finding that persists across the update remains visible. An evidence refresh can change the decision without changing the policy or binary.

## Use

Build with Go 1.26 or later. The current tests use Git 2.56.1.

```sh
go build -o /tmp/vee ./cmd/vee
/tmp/vee sync --from /path/to/prepared-evidence.json --evidence /path/to/evidence.json
/tmp/vee review --staged --evidence /path/to/evidence.json
/tmp/vee review --staged --evidence /path/to/evidence.json --format json
```

Keep the evidence file outside the changes being reviewed. By default, review looks for `vee/evidence.json` in the user configuration directory. A review with no required lookups can run without evidence. Sync validates and atomically installs a file prepared by a trusted source. Sync preserves the source's timestamp and rejects expired or future-dated imports. Review requires a snapshot generated within the past 30 days for required lookups. The [evidence format and current contract](docs/specs/offline-vuln.md) describe what a producer must supply.

Review reads local Git data and local evidence. It runs no detector and performs no implicit downloads. Exit `0` allows the change, `3` reports incomplete required evidence or unsupported scope, and `4` reports a newly introduced advisory. Execution failures return `1` and invalid invocation returns `2`. On a policy violation, vee can suggest the lowest newer stable release in the same module and major version with a complete, clean observation in the snapshot. The original review stays blocked.

## Scope and status

The current CLI covers changed `require` versions in regular staged `go.mod` files, including additions and removals. Workspace changes and unsupported declaration contexts can block with an explicit reason. A decision applies to the reviewed declarations and imported findings. Resolved versions, transitive dependencies, vulnerable code reachability, and build results are outside this scope.

Automatic evidence collection, a bundled vulnerability detector, retraction and release-age checks are pending. The [provider decision](docs/adr/0005-delegate-vulnerability-detection.md) records why a tested provider profile still needs to establish exact-target coverage. The [MVP proposal](docs/specs/mvp.md), [architecture](docs/architecture.md), [threat model](docs/threat-model.md), and [implementation plan](docs/roadmap.md) describe the broader design.

See the [contribution guide](CONTRIBUTING.md) for commit messages and pull requests. The [documentation index](docs/README.md) lists development guides and design references.

## Development setup

See the [development guide](docs/development.md#documentation-tooling) to set up and run documentation checks. Run `make help` to list the available targets.
