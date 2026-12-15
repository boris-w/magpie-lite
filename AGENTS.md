# Notes for coding agents

## Subsystem design and review

Before changing a documented subsystem, read its
[design reference](docs/subsystems/README.md) and verify the linked source.
When preparing or reviewing a PR, follow the same page's documentation update,
semantic change description, and review rules.

## Code standards

Write and review changes against the [code standards](docs/code-standards.md).

## Community PRs

Before reviewing a community PR, read [contributors](docs/contributors.md):
what stops a review for possible harm, what is closed unreviewed, and the
authors whose PRs are closed on sight.

## Lessons

Before changing code, read [LESSONS.md](LESSONS.md): what recent merged
work got wrong and the rule that would have caught it.

## Lite scope

Keep Magpie's original UI for gateway, routing, usage, MCP and skill management.
Check the [runtime boundaries](docs/subsystems/README.md) before porting a fix from upstream.
Preserve the separation of the gateway's credentials, the Library's per-client
configuration and Lite's own configuration directory.

The repository's [CI workflow](.github/workflows/ci.yml) builds on GitHub-hosted
runners. Use isolated fixtures for client integrations. Keep credentials and
personal configuration out of tests and release artifacts.
