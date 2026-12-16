# Browser and integration tests

[GitHub Actions](https://github.com/boris-w/magpie-lite/actions/workflows/ci.yml) runs the [CI workflow](../../../.github/workflows/ci.yml) on GitHub-hosted machines for pushes, pull requests and manual runs. Choose **Actions → CI → Run workflow** to verify a branch. No personal account, provider key, local client, self-hosted runner or workstation build is needed.

| Job | Coverage |
| --- | --- |
| Go vet and tests | Reject retired source directories. Fetch dependencies, then run `go vet` and every Go package with `nogui` in an isolated container with loopback networking. |
| Browser / integration | Build a real executable with packed assets and run [lite.test.cjs](lite.test.cjs) in Chromium and WebKit in English, Simplified Chinese, Traditional Chinese, Japanese and German. |
| Browser / gateway | Provider keys, gateway key routing, tool usage and the original Library sidebar. |
| Browser / panel | Original tray pages, switching between usage and routing, allowance cards, panel sizing and fallback from retired tabs. |
| Browser / mcp | The `mcp-*` and `library-mcp-*` browser tests, including the router, server health and editing. |
| Browser / skills | The `skill-*` browser tests plus skill creation and client assignment. |
| Docker image | Boot the gateway and Web listener without external networking, check the Library and verify the optional Git executable. |
| Package | Build both CPU architectures for macOS, Windows and Linux. Vet the macOS and Windows desktop code. Compile the Windows desktop and client configuration tests. Run the client configuration suite and selected window tests on Intel macOS and verify the architecture and signature of both Mac bundles. |

The browser regression jobs exercise a selected subset of the upstream test directory. They default to Chromium with an English desktop viewport. Some fixtures require both engines, multiple languages or narrow windows. The integration job runs all ten browser/language combinations. Platform-specific tests that require a signed-in desktop are separate from the browser checks.

## What is isolated

[Client connection tests](lite.test.cjs) use temporary Claude Code and Codex homes. They preview and apply both modes, switch keys, select a routing group, restore prior fields and check that unrelated settings survive. The test reads JSON and TOML and sends requests to the simulated vendor after stopping the gateway. It never launches either client or uses an account. Python 3.11 or later supplies `tomllib` on the hosted Linux runner.

The integration test starts the gateway with a temporary home, fake credentials and a loopback model and MCP service. It rejects retired HTTP and CLI paths, creates a provider, sends ordinary and streaming requests, checks saved key order, runs tools through the MCP router and creates and edits a real skill. It verifies writes and removals in a temporary Cursor configuration while keeping an unrelated entry. The test removes its own temporary home on exit.

## Artifacts and releases

Open the run summary for browser screenshots, per-platform packages and the Go test totals. CI artifacts expire after five days. The branch packages use `v0.0.0`. On a release tag, packages use the tag version. Only a successful tag run on `boris-w/magpie-lite` can prepare a draft with the six archives and `SHA256SUMS`. Publishing the draft is a separate step.

For a failed check, use the first failing step and the named test in the log. A build or vet failure can stop the Go job before tests run. A missing browser should be fixed in CI setup. Keep the interaction assertions and use fresh fixture data for changes in the retained pages.
