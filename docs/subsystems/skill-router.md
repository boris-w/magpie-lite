# Skill router

A skill contains a `SKILL.md` file. [Skill management](../../internal/library/skills.go) and [synchronization](../../internal/library/sync.go) install the assigned skills as links or copies in selected clients. Existing local skills can conflict with an assignment. The Library presents the conflict for resolution and can return imported skills to their original locations.

[SetSkillRouter](../../internal/library/skill_router.go) changes the global switch. With routing enabled, supported clients get a generated skill named `magpie-skills` by default. Its description and index refer to the individual assigned skills. The router can use another valid name. `SkillRouterHow` keeps an individual skill direct when requested. Copy-only clients or clients with a conflicting name can keep separate entries. The client view exposes why a router was skipped.

For assigned Claude Code skills, `routerAllow` manages the specific read rules needed for the routed directories in `permissions.allow`. The implementation tracks its own changes, keeps unrelated rules and reports invalid configuration rather than overwriting it.

[Router page tests](../../internal/gui/tests/skill-router.test.cjs) check the switch and exceptions. The [integration test](../../internal/gui/tests/lite.test.cjs) edits a skill, unassigns it, restores the assignment and removes the skill in a temporary client directory.
