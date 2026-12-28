# ADR 0017. Require explicit opt-in for project settings

Status — **Accepted**. See [Discussion #185](https://github.com/gkzz/vee/discussions/185#discussioncomment-20654034).

## Context and drivers

[Discussion #124](https://github.com/gkzz/vee/discussions/124) deferred persistence for a single output preference. [Spike 1](https://github.com/gkzz/vee/pull/184) shows that two comparison choices can reuse existing code. It does not establish recurring discrepancies between developers and CI. Collect examples during [dogfooding](https://github.com/gkzz/vee/issues/114) as requested in [the roadmap decision](https://github.com/gkzz/vee/discussions/169#discussioncomment-20645229).

Reviewers need to reproduce a scope, trust that a PR cannot hide its lock updates and run without setup or external tools. Existing scripts may assume that a bare JSON command always selects v1.

## Options

| Selection | Benefit | Cost |
| --- | --- | --- |
| Automatic | Same short command locally and in CI | A new baseline can change the schema and remove the CLI route to declaration-only comparison |
| Explicit opt-in | Protect every existing invocation | Each caller must remember to enable settings |
| Automatic with opt-out | Short default and a way to keep caller control | Existing consumers still need an audit before enabling the file |
| Shared script or workflow | Preserve the current contract | Local runs outside the wrapper can diverge |

## Decision

Require an explicit request to read project settings. Existing invocations keep their scope even when a repository adds a file. An opt-out would only protect callers that changed their scripts. The [reader experiment](../../specs/project-settings.md#reader-experiment) shows how a script can miss a lock update. Even a reader that checks the version cannot tell whether v1 includes `min_version` from that number alone.

Use the [snapshot contract](../../specs/git-snapshot.md). Read HEAD for the index and the unique merge base for revisions. The working tree changes independently of those objects. Reading the index or target would let the reviewed changes disable their own checks. A baseline can still contain invalid data. It has no authority to execute commands, fetch objects or alter a checkout.

The snapshot reader owns bounded Git access and file type checks. The CLI owns the JSON input and precedence. Return resolved options by value before filtering lock paths. This keeps the state change visible and avoids mutating caller options during validation as in the spike callback. Use one result for both inventories and staged revalidation. Leave comparison, report generation and offline rendering unchanged under [ADR 0015](0015-go-package-layout.md).

## Consequences and deferred decisions

The [settings contract](../../specs/project-settings.md) leaves the [local action](0016-vee-diff-action.md) unchanged. It never requests project settings. A false input still omits its feature flag and cannot enable the feature through a repository default.

During [#114](https://github.com/gkzz/vee/issues/114), record missed opt-ins, repeated differences between local and CI reviews, and cases where a shared script falls short. Assess consumer migration costs before revisiting automatic settings or `--no-config`.

The current planner already visits known counterparts on lock-only edits. No reverse index or discovery engine is needed. Treat new paths as a separate compatibility decision. A future manager may reuse feature objects but must own its own defaults and matching rules. Leave editor checks, migrations and typo suggestions to [#186](https://github.com/gkzz/vee/issues/186).
