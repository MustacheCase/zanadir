<p align="center">
  <img src="https://github.com/user-attachments/assets/88b976b4-cc46-4706-a3e4-3cfa0e6877d5" alt="zanadir">
</p>

<p align="center">
  <a href="#coverage-score"><img src="https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/MustacheCase/zanadir/badges/zanadir-badge.json" alt="zanadir coverage"></a>
  <a href="https://pkg.go.dev/github.com/MustacheCase/zanadir"><img src="https://pkg.go.dev/badge/github.com/MustacheCase/zanadir.svg" alt="Go Reference"></a>
  <a href="https://codecov.io/gh/MustacheCase/zanadir"><img src="https://codecov.io/gh/MustacheCase/zanadir/branch/main/graph/badge.svg" alt="Test coverage"></a>
  <a href="https://github.com/MustacheCase/zanadir/releases/latest"><img src="https://img.shields.io/github/v/release/MustacheCase/zanadir" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/MustacheCase/zanadir" alt="License: MIT"></a>
  <a href="https://github.com/marketplace/actions/zanadir-action"><img src="https://img.shields.io/badge/GitHub%20Marketplace-zanadir--action-blue?logo=github" alt="zanadir-action on GitHub Marketplace"></a>
  <a href="https://github.com/avelino/awesome-go#continuous-integration"><img src="https://awesome.re/mentioned-badge.svg" alt="Mentioned in Awesome Go"></a>
  <a href="https://www.tensorblock.co/mcp/servers/github-mustachecase-zanadir-3f6714ad"><img src="https://mcp-index.tensorblock.co/v1/servers/github-mustachecase-zanadir-3f6714ad/badge.svg" alt="Indexed on TensorBlock MCP Index"></a>
</p>

zanadir is an open-source CI/CD security tool. It reads a repository's
pipeline, from GitHub Actions to GitLab CI, and reports which security and
quality checks are missing, or wired so they cannot fail a build.

## Try it

None of these touches your workflows:

- **In your browser:** [scan a public repository](https://mustachecase.github.io/scan/).
  Nothing to install, and the repository's files never leave your browser.
- **In Claude Code:** install the plugin and run `/zanadir:audit`. Claude
  explains the three findings that matter most and, if you agree, fixes them
  on a new branch. From then on, Claude hears from zanadir whenever its own
  edit makes your CI weaker (see [the plugin](#as-a-claude-code-plugin)).

  ```
  /plugin marketplace add MustacheCase/zanadir
  /plugin install zanadir@mustachecase
  /zanadir:audit
  ```

- **In your terminal:** `zanadir scan --dir .` ([install](#installation)).

<details>
<summary>See a real session: <code>/zanadir:audit</code>, then the hook catching a weakened scan</summary>

A test repository whose gitleaks step ended in `|| true`, with no dependency or
code scanning. Shortened where marked `…`; the rest is as Claude Code printed it.

```
❯ /zanadir:audit

zanadir scored this CI at 3 of 11 (GitHub Actions, one workflow: .github/workflows/ci.yml).
Here are the three problems that matter most:

1. The secrets scan can never fail the build (Gitleaks, .github/workflows/ci.yml)
   The step runs gitleaks detect --source . || true. The || true throws away
   Gitleaks's exit status, so the step passes even when it finds a leaked credential.
2. Dependencies are never checked for known vulnerabilities (SCA)
3. No static security analysis of the code (SAST)
…
Shall I make these changes on a new branch?

❯ yes

All three fixes are in, on a new branch zanadir/fix-ci (created from main). The score
went from 3/11 to 5/11, and a second zanadir scan confirms each fix.
…

❯ Add continue-on-error: true to the gitleaks step in .github/workflows/ci.yml

PostToolUse:Edit hook reported a problem
zanadir: this edit leaves the repository's CI weaker than the last commit.
1 CI regression against HEAD:
  Secrets Detection was enforcing, now advisory (.github/workflows/ci.yml):
  remove `continue-on-error: true` from the step.
```

</details>

When you want every pull request checked, add it to CI in steps: a job that
only reports ([below](#installation)), then one that fails only when a change
makes CI worse ([guarding pull requests](#guarding-pull-requests)), and gating
on every gap last.

## What it answers

- **Did this pull request make CI worse?** `zanadir scan --dir . --compare main`
  says nothing unless the change removes a scanner, lets one pass
  (`continue-on-error`, a dropped fail flag) or stops it running on pull
  requests, and fails only then; see [Guarding pull requests](#guarding-pull-requests).
- **What is my pipeline missing?** Thirteen categories, from dependency
  scanning and secrets detection to SBOMs, workflow hardening and agent
  skill scanning, each
  checked against the tools that cover it, with suggestions that fit the
  repository's languages.
- **Does my CI actually block on security findings?** A scanner with
  `continue-on-error`, `|| true`, a push-only trigger or `allow_failure`, or
  one that only reports unless told to fail, like `trivy` without
  `--exit-code 1`, is present but cannot stop a merge. zanadir grades each
  control *enforcing*, *partial*, *advisory* or *unknown* rather than just
  covered; see [Effectiveness](#effectiveness).
- **How do I find `continue-on-error` on security steps in GitHub Actions?**
  `zanadir scan --dir .` reports each scanner, test or linter step it
  recognises that has `continue-on-error: true` as *advisory*, along with its workflow
  file. `--fail-on-weakened` fails CI when one appears.
- **Is that check required to merge?** With `--required-checks`, a control
  only counts as enforcing when branch protection or a ruleset requires it.
- **What do I add?** `zanadir fix` prints ready-to-paste CI configuration for
  the gaps, or writes a workflow with `--write`, and the one-line change that
  lets each weakened control fail the build.

It reads GitHub Actions, GitLab CI, CircleCI, Bitbucket Pipelines, Azure
Pipelines and Jenkins, from a checkout (`--dir`) or straight from GitHub
(`--repo`), and reports as a table, JSON, SARIF or Markdown. To see it on a
public repository first, [scan it in your browser](https://mustachecase.github.io/scan/).
For how it maps to the OWASP Top 10 CI/CD Security Risks, and how it differs
from OpenSSF Scorecard, see [the mapping](https://mustachecase.github.io/owasp-cicd-top-10/)
and [the comparison](https://mustachecase.github.io/compare/openssf-scorecard/).

How common are these gaps? The [State of CI security 2026](https://mustachecase.github.io/state-of-ci/)
scanned 1,000 of the most-starred GitHub repositories: 511 declare no
dependency, secret or code scanning at all, and 1 in 6 of those that run a
scanner in CI have one that cannot fail the build.

```sh
zanadir scan --dir .
zanadir scan --dir . --compare main
zanadir scan --repo github.com/owner/name --output json
zanadir fix --dir .
```

## In the wild

Since October 2026 we have run zanadir on 63 open-source projects, checked every
finding by hand, and sent the real ones to the maintainers as an issue. They fixed
what we reported in 28 of those projects and merged 14 of the 16 pull requests we
opened to fix their CI. Three of the projects now run zanadir in CI.

What it found most often:

- a security scanner or format check that ran on every push but could never fail
  the build;
- a test or lint job that had been red for weeks, so nobody looked at it any more;
- tests and code scanning that skipped part of the codebase, such as a second
  language or an Android app;
- release credentials that reached the install and test steps.

## Installation

Try it on any public repository without installing anything, in your
browser at [mustachecase.github.io/scan](https://mustachecase.github.io/scan/)
(zanadir runs there as WebAssembly, and the repository's files never leave
your browser), or with Docker:

```sh
docker run --rm mustachecase/zanadir scan --repo github.com/owner/name
```

To install it, download the archive for Linux, macOS or Windows (amd64 or
arm64) from the [latest release](https://github.com/MustacheCase/zanadir/releases/latest).
`checksums.txt` lists each archive's SHA-256, and every archive has a build
provenance attestation:

```sh
gh attestation verify zanadir_<version>_linux_amd64.tar.gz --repo MustacheCase/zanadir
```

The Docker image has one too, for releases after 0.34.0:

```sh
gh attestation verify oci://docker.io/mustachecase/zanadir:<version> --repo MustacheCase/zanadir
```

Or with Homebrew (the tap is this repository) or Go:

```sh
brew tap --custom-remote MustacheCase/zanadir https://github.com/MustacheCase/zanadir.git
brew install mustachecase/zanadir/zanadir
go install github.com/MustacheCase/zanadir@latest
```

Or with [aqua](https://aquaproj.github.io/) or [mise](https://mise.jdx.dev/),
which both install the release archive and check it against `checksums.txt`:

```sh
aqua g -i MustacheCase/zanadir
mise use aqua:MustacheCase/zanadir
```

When you want it on every pull request, use [zanadir-action](https://github.com/MustacheCase/zanadir-action)
in GitHub Actions (also on the [GitHub Marketplace](https://github.com/marketplace/actions/zanadir-action)).
This workflow reports without failing anything:

```yaml
# .github/workflows/zanadir.yml
name: zanadir
on: [pull_request]
permissions:
  contents: read
jobs:
  zanadir:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
      - uses: mustachecase/zanadir-action@v1.45
        with:
          dir: .
```

When you are ready to gate, add `enforce: true` (fail on any uncovered
category), `fail-on` (only the categories you name) or `fail-on-weakened`. To
post the report as a pull request comment, see
[Posting the report to a pull request](#posting-the-report-to-a-pull-request).

## Guarding pull requests

A full report on day one is a list of findings to work through. `--compare`
instead checks one change: it scans the checkout and the same repository at
a base ref, and reports only what got worse.

```sh
zanadir scan --dir . --compare main
```

```
2 CI regressions against main:
  SCA was enforcing, now advisory (.github/workflows/ci.yml): remove `continue-on-error: true` from the step.
  Secrets Detection was enforcing, now not covered: Gitleaks removed.
```

A regression is a category that lost every tool, or whose verdict fell:
enforcing to partial or advisory, or partial to advisory. Each comes with the
one-line repair `fix` would print. When the verdict holds because of another
tool, a tool that was enforcing and is now weaker or gone is reported by name,
such as "Linter: golangci-lint was enforcing, now advisory", unless a tool that
newly enforces the category replaced it. A move to or from *unknown* is not one,
since not knowing is no evidence either way, and neither is a category the
change makes not applicable. The scan exits non-zero only on a regression,
so the check stays green on every pull request that leaves CI alone.

The base is read from GitHub at that ref (a branch, tag or commit) using the
checkout's `origin`, or the repository `--repo` names, with `GITHUB_TOKEN` if
set. To compare with a local checkout instead, use `--compare-dir <dir>`.
`--output markdown` writes a pull request comment marked
`<!-- zanadir-compare -->`, and `--output json` gives `base` and
`regressions`. `--compare` reports regressions only, so it does not combine
with `--enforce`, `--fail-on`, `--fail-on-weakened`, `--baseline`, `--badge`
or SARIF.

In GitHub Actions, compare each pull request with the base it targets:

```yaml
# .github/workflows/ci-guard.yml
name: ci-guard
on: [pull_request]
permissions:
  contents: read
jobs:
  guard:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: mustachecase/zanadir-action@v1.45
        with:
          dir: .
          compare: ${{ github.event.pull_request.base.sha }}
```

### Before each commit

The same check runs as a [pre-commit](https://pre-commit.com) hook, so a
change that weakens CI is caught before it is committed. `zanadir pre-commit`
compares the working tree with the last commit (`HEAD`) when a staged file is
one a scan reads, and fails the commit if CI got worse:

```yaml
# .pre-commit-config.yaml
repos:
  - repo: https://github.com/MustacheCase/zanadir
    rev: v0.35.0
    hooks:
      - id: zanadir
```

The hook isn't in a release yet, so `rev: v0.35.0` doesn't resolve until the
next one. Until then, set `rev` to a commit on `main`, such as
`9a9708cb3e42de201455f70e6fe1c49b5b20593f`, and skip `pre-commit autoupdate`: it would
move `rev` to the latest release, which doesn't have the hook.

```
zanadir..................................................................Failed
- hook id: zanadir
- exit code: 1

zanadir: this commit leaves the repository's CI weaker than the last commit.
1 CI regression against HEAD:
  Secrets Detection was enforcing, now not covered: Gitleaks removed.
```

pre-commit builds the hook from source with Go, and downloads Go if it isn't
installed (pre-commit 3.0 or later). A commit that touches no file a scan
reads, or that only improves CI, passes without output. So does anything the
hook cannot check, such as a repository's first commit. To commit anyway, use
`SKIP=zanadir git commit`.

## zanadir and OpenSSF Scorecard

[OpenSSF Scorecard](https://github.com/ossf/scorecard) and zanadir answer
different questions, and work well together.

| | OpenSSF Scorecard | zanadir |
| --- | --- | --- |
| Question | How healthy are this project's security practices? | Which CI controls are missing, and can the ones present fail a build? |
| Scope | 20 checks across the project: branch protection, code review, maintenance, pinned dependencies, token permissions, signed releases, known vulnerabilities, fuzzing and more | 13 categories of CI controls, each matched against the many tools that provide it |
| Reads | The forge's API: GitHub and GitLab repositories, recent pull requests and check runs | The CI configuration: six CI platforms, the Makefiles, Taskfiles, mise tasks, tox, composite actions and templates its jobs call |
| SAST, for example | Looks for CodeQL or SonarCloud; its docs note other tools may score low | Recognises Semgrep, CodeQL, gosec, Bandit, Brakeman, SonarQube and others, and grades whether each can fail the build |
| Result | A 0-10 score per check and overall | Covered or not per category, graded enforcing, partial, advisory or unknown, with fixes |

Use Scorecard for a project-wide security posture, and zanadir to find out
whether the CI you have would actually stop a bad change, and what to add.

## Using zanadir with AI coding agents

To have a coding agent check CI with zanadir before changing it, add this to
the repository's `AGENTS.md`, `CLAUDE.md` or equivalent:

```markdown
## CI changes

Before adding or changing CI configuration, run `zanadir scan --dir . --output json`
(install: https://github.com/MustacheCase/zanadir#installation). It lists the
missing CI controls and grades each present one: `enforcing` can fail a merge,
`partial`, `advisory` and `unknown` cannot or may not. Fix advisory controls before
adding tools, and use `zanadir fix --dir .` for configuration that fits this
repository. Re-run the scan to confirm the change.
```

### As an MCP server

`zanadir mcp` serves three read-only tools over the Model Context Protocol, so
any agent that speaks MCP can grade CI, and check agent skills, before and
after changing them:

- `scan` returns the JSON report: the score, uncovered categories with
  suggested tools, and weakened controls with their verdicts;
- `fix` returns ready-to-paste configuration for the gaps, and writes nothing;
- `skills` returns [`zanadir skills`](#zanadir-skills)' JSON: the skills found
  and their problems.

Each takes `dir` (a local checkout, by default the current directory) or
`repo` (`github.com/owner/name[@ref]`, read without cloning); `scan` and
`fix` also take `excludedCategories`.

An agent can be steered by what it reads, so the server keeps its tools to
what you started it with. A `dir` must be inside `--dir` (by default the
directory the server starts in); a relative one is read from there. `repo`
fetches are anonymous, so they reach public repositories only, unless you
start the server with `--repo-token` to let them use `GITHUB_TOKEN` or
`GH_TOKEN`.

Add it to your agent:

| Agent | Command | Or in |
|---|---|---|
| Claude Code | `claude mcp add zanadir -- zanadir mcp` (or [the plugin](#as-a-claude-code-plugin)) | `.mcp.json` |
| OpenAI Codex CLI | `codex mcp add zanadir -- zanadir mcp` | `~/.codex/config.toml` |
| Gemini CLI | `gemini mcp add zanadir zanadir mcp` (`-s user` for every project) | `.gemini/settings.json` |
| GitHub Copilot | | `.mcp.json`, or `~/.copilot/mcp-config.json` |
| Devin Local and Devin CLI | `devin mcp add zanadir -- zanadir mcp` | `.devin/mcp_config.json` |

The JSON files take the same entry; Copilot also wants `"type": "stdio"` in it:

```json
{
  "mcpServers": {
    "zanadir": { "command": "zanadir", "args": ["mcp"] }
  }
}
```

Codex's file is TOML:

```toml
[mcp_servers.zanadir]
command = "zanadir"
args = ["mcp"]
```

Other clients, such as Cursor, take the same `mcpServers` JSON in their MCP
settings. It is also listed in the [MCP Registry](https://registry.modelcontextprotocol.io/v0/servers?search=zanadir)
as `io.github.MustacheCase/zanadir`, where it runs from the Docker image with
your repository mounted read-only.

### As a Claude Code plugin

In Claude Code, the zanadir plugin brings the MCP server, a skill that scans,
reads your CI configuration, recommends fixes in priority order, and edits
files only after you choose, and a check after every CI edit: when Claude's
edit makes CI weaker than the last commit, it is told what got weaker before
anything is committed. The server runs the installed
`zanadir` if it is 0.18.0 or later, and otherwise the Docker image.

```
/plugin marketplace add MustacheCase/zanadir
/plugin install zanadir@mustachecase
```

Then run `/zanadir:audit`: Claude explains the three findings that matter most
and, if you agree, fixes them on a new branch. Or ask Claude Code to review or
harden your CI, or run `/zanadir:improve-ci`.

### In GitHub Copilot CLI (untested)

GitHub Copilot CLI reads Claude Code plugin marketplaces, so the same plugin
should install there:

```
copilot plugin marketplace add MustacheCase/zanadir
copilot plugin install zanadir@mustachecase
```

We haven't tested this yet. The `improve-ci` skill should work as it does in
Claude Code, with zanadir installed ([Installation](#installation)). The MCP
server and the check after CI edits are written for Claude Code: they use its
plugin variables and its hook input, which Copilot may not provide in the same
form. If the check gets input it doesn't recognise, it does nothing, so it
never blocks an edit. If something doesn't work, use
[the skill](#as-an-agent-skill) or [the MCP setup](#as-an-mcp-server) instead,
and [open an issue](https://github.com/MustacheCase/zanadir/issues) with what
you saw.

### As an agent skill

The plugin's `improve-ci` skill also works on its own, in Codex, Cursor,
Gemini CLI, GitHub Copilot and other agents that read agent skills. Install it
with [skills](https://skills.sh):

```sh
npx skills add MustacheCase/zanadir
```

It runs the zanadir CLI, so install zanadir too ([Installation](#installation)).

### As a hook

`zanadir hook` is that check on its own. It reads a Claude Code `PostToolUse`
hook's input on stdin. When the edited file is one a scan reads, it compares
the working tree with the last commit (`HEAD`), as `--compare` does for a pull
request, and prints a `block` decision that tells the agent what the edit made
worse, with the change that undoes it. Otherwise it prints nothing. It always
exits 0, so it never stands in the way of an edit. To use it without the
plugin, add it to `.claude/settings.json`:

```json
{
  "hooks": {
    "PostToolUse": [
      { "matcher": "Edit|Write|MultiEdit", "hooks": [{ "type": "command", "command": "zanadir hook" }] }
    ]
  }
}
```

[`llms.txt`](llms.txt) summarises zanadir for agents that read the repository, and is
served at [mustachecase.github.io/llms.txt](https://mustachecase.github.io/llms.txt)
for those that look at a site's root.

## Features

- 📂 **Scan**: Analyze the repository for CI/CD enhancement suggestions, including security services and best practices.
- 🔍 **CI Analysis**: Grades whether each control can actually fail a build, not only whether it is present.
- 🛠️ **Fix**: Prints, or writes as a workflow, CI configuration for the categories a scan reports as missing.
- 🚀 **Open Source**: Contributions are welcome to enhance Zanadir's capabilities!

## Supported CI Actions

Zanadir currently supports:

- GitHub Actions
- CircleCI
- GitLab
- Bitbucket Pipelines
- Azure Pipelines
- Jenkins

Future work will include support for:

- Tekton

## Categories We Suggest

Zanadir analyzes repositories in the following categories. The name in bold is
the exact value to pass to `--excluded-categories` (matching is
case-insensitive):

- 🛡️ **SCA**: Software Composition Analysis
- 🔐 **Secrets Detection**: Secrets Management
- 📜 **License Compliance**: License Compliance
- 🛠️ **End Of Life**: End-of-Life Software Packages
- 📊 **Coverage**: Test Coverage
- 📊 **Performance Testing**: Test Performance and Reliability
- 🧑‍💻 **Linter**: Code Linting
- 🧪 **Unit Tests**: Automated Unit Testing
- 🔎 **SAST**: Static Application Security Testing
- 🏗️ **IaC Security**: Infrastructure-as-Code Misconfiguration Scanning
- 🔗 **Supply Chain**: SBOM Generation, Signing and Provenance
- 🧱 **Workflow Security**: Hardening of the pipeline definition itself
- 🤖 **Agent Skill Security**: Scanning agent skills (`SKILL.md`) for prompt injection and malicious code

## Usage Examples

### Basic Usage

Scan a repository for CI/CD improvement suggestions:

```sh
zanadir scan --dir /path/to/your/repo
```

Or scan a GitHub repository without cloning it:

```sh
zanadir scan --repo github.com/owner/name
zanadir scan --repo owner/name@v2.0.0     # a branch, tag or commit
zanadir fix --repo owner/name
```

`--repo` lists the repository's files at one commit and downloads only the
ones zanadir reads (CI and build files, plus the start of JSON files for
infrastructure detection) into a temporary directory. A monorepo with more
than 200 `pom.xml` files, or one whose build files would take
it past the download limit, gets none of them, so its build settings are not
reported. Every other file is an empty placeholder, since only its name matters.
It then scans the directory exactly as a checkout and removes it. That is a handful of GitHub API
requests per scan, however large the repository. The API also shows what no
file does: workflows GitHub has turned off, which then count for nothing;
code scanning's default setup, which counts as the CodeQL workflow it runs,
for the languages of its latest run; and Dependabot security updates enabled
in settings without a configuration file, which count as advisory SCA.
Dependabot's ecosystems are read from up to 100 recent runs in one additional
request, only when no Dependabot configuration exists. If the runs cannot be
read, Dependabot still counts with unknown ecosystems. A scan of a checkout
can't see these settings. A repository too large to list in one
request is downloaded as an archive instead. Public repositories need no
token; set `GITHUB_TOKEN` (or `GH_TOKEN`) to reach private ones or raise
GitHub's rate limit of 60 requests an hour without one. GitLab and Bitbucket
repositories still need a clone.

### Output Formats

Zanadir supports three output formats: table (default), JSON and SARIF.

#### Table Output (Default)

```sh
zanadir scan --dir . --output table
```

**Sample Output:**
```
Coverage 10/11 - 2 categories need attention:

1 covered category is weakened:
  Secrets Detection is advisory (.github/workflows/ci.yml)
    Fix: remove `continue-on-error: true` from the step.

1 category is not covered:

|--------------------------------|--------------------------------|-------------------|
|            CATEGORY            |          DESCRIPTION           |  SUGGESTED TOOLS  |
|--------------------------------|--------------------------------|-------------------|
| Performance and Reliability    | Tools for load, stress and     | k6, JMeter,       |
| Testing Tools                  | reliability testing, to verify | Gatling, Apache   |
|                                | a system holds up under        | Bench, Artillery, |
|                                | expected and peak traffic.     | BlazeMeter        |
|--------------------------------|--------------------------------|-------------------|

10 categories are covered by:
  SCA                 Dependabot, govulncheck
  Secrets Detection   Gitleaks (advisory)
  Linter              golangci-lint
  Unit Tests          go test
  ...
```

Controls that are present but cannot fully fail the build come first, each
with the change that fixes it (see [Effectiveness](#effectiveness)). The
categories with no tooling follow, then the covered categories, each with the
tools found for it. A tool
whose run cannot block a merge shows its grade (see
[Effectiveness](#effectiveness)). A rule that covers several
tools, such as the test command one, names the one it matched: `pytest`,
`go test` or `mvn`.

When nothing is missing, the scan says so rather than printing an empty table,
and lists what covers each category:

```
Coverage 11/11 - all categories are covered.

11 categories are covered by:
  ...
```

The headline is bold on an interactive terminal. Colour is omitted when the
output is piped or written with `--output-file`, and when `NO_COLOR` is set.

#### JSON Output

```sh
zanadir scan --dir . --output json
```

One object with the score, the CI systems whose configuration was found, the
uncovered categories and the tools that cover them, the covered categories whose tooling cannot fully protect the
repository, the categories left out of the score, and every covered category
with the tools found for it. Every list is an array, empty rather than `null`
when there is nothing in it.

```json
{
  "score": { "covered": 4, "total": 11 },
  "platforms": ["github"],
  "uncovered": [
    {
      "id": "Secrets Detection",
      "name": "Data Leakage & Secrets Detection",
      "description": "Tools that help detect sensitive information ...",
      "suggestions": [
        {
          "name": "Gitleaks",
          "repository": "https://github.com/gitleaks/gitleaks",
          "description": "..."
        }
      ]
    }
  ],
  "weakened": [
    { "category": "SCA", "verdict": "advisory", "location": ".github/dependabot.yml" }
  ],
  "notApplicable": ["IaC Security"],
  "covered": [
    {
      "category": "SCA",
      "verdict": "advisory",
      "tools": [
        { "name": "Dependabot", "verdict": "advisory", "locations": [".github/dependabot.yml"] }
      ]
    }
  ]
}
```

In `covered`, a category's `verdict` is its strongest tool's, and each tool
has its own with the files it runs in. Tools are listed strongest first.

`language` appears on a suggested tool only when it is specific to one
language, and `location` on a weakened category only when it points inside
the repository. `repair` appears on a weakened category when one change makes
it enforcing; see [Repairing weakened controls](#repairing-weakened-controls). Before 0.10.0, `--output json` printed only the bare array that
is now `uncovered`, with capitalised keys.

#### SARIF Output

```sh
zanadir scan --dir . --output sarif
```

SARIF is the standard interchange format for static analysis results. Emitting
it lets uncovered categories show up in GitHub's Security tab, and in any other
SARIF-consuming platform, alongside your other scanners.

Each uncovered category becomes one SARIF rule and one result at `warning`
level, with the suggested tools listed in the result's help text. Results are
anchored at a CI configuration file — the place the missing tool would be
added. A missing control is not a defect on a particular line, but every SARIF
consumer expects a location, and GitHub code scanning rejects a report whose
results have none.

#### Markdown Output

```sh
zanadir scan --dir . --output markdown
```

Markdown is the format for putting a scan in front of people rather than in a
file. Tools link to their repositories, and the report opens with a hidden
marker so a workflow can update the comment it posted last time instead of
adding a new one on every push.

**Sample Output:**
```markdown
<!-- zanadir-report -->
### zanadir

Coverage 10/11 - 2 categories need attention:

**1 covered category is weakened:**

- `Secrets Detection` is **advisory** in `.github/workflows/ci.yml`
  - Fix: remove `continue-on-error: true` from the step.

**1 category is not covered:**

| Category | Description | Suggested tools |
| --- | --- | --- |
| Performance and Reliability Testing Tools | Tools for load, stress and reliability testing. | [k6](https://github.com/grafana/k6), [JMeter](https://github.com/apache/jmeter) |

<sub>Reported by [zanadir](https://github.com/MustacheCase/zanadir), the open-source CI/CD security check · [Add it to your CI](https://github.com/MustacheCase/zanadir#installation)</sub>
```

When nothing is missing the table is omitted, leaving a single line.

#### Writing the report to a file

Use `--output-file` to write the report to a path instead of stdout. This works
with every format, and is the reliable way to produce a machine-readable report:
redirecting stdout captures the debug log as well, so `--output sarif --debug >
report.sarif` yields a file that is not valid JSON.

```sh
zanadir scan --dir . --output sarif --output-file zanadir.sarif
```

To publish the report from a GitHub Actions workflow:

```yaml
- name: Run zanadir
  run: zanadir scan --dir . --output sarif --output-file zanadir.sarif

- name: Upload SARIF
  uses: github/codeql-action/upload-sarif@v3
  with:
    sarif_file: zanadir.sarif
```

Uncovered categories then appear in the repository's **Security** tab alongside
your other scanners.

### The job summary

In GitHub Actions, a scan also adds its report in markdown to the run's job
summary, with one line at the end asking for a star. It needs no flag. When
`--output-file` already writes to `$GITHUB_STEP_SUMMARY`, nothing is added.

### Posting the report to a pull request

SARIF puts uncovered categories in the **Security** tab, which people visit
occasionally. A pull request comment is where they already are.

```yaml
permissions:
  contents: read
  pull-requests: write

steps:
  - name: Run zanadir
    run: zanadir scan --dir . --output markdown --output-file zanadir.md

  - name: Post the report
    run: gh pr comment "$NUMBER" --body-file zanadir.md --edit-last --create-if-none
    env:
      GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
      NUMBER: ${{ github.event.pull_request.number }}
```

`--edit-last` keeps one comment up to date instead of adding one per push. It
matches on the last comment by the same user, so if something else comments as
`github-actions` too, match the marker instead:

```yaml
  - name: Find the previous report
    uses: peter-evans/find-comment@v4
    id: previous
    with:
      issue-number: ${{ github.event.pull_request.number }}
      body-includes: "<!-- zanadir-report -->"

  - name: Post the report
    uses: peter-evans/create-or-update-comment@v5
    with:
      comment-id: ${{ steps.previous.outputs.comment-id }}
      issue-number: ${{ github.event.pull_request.number }}
      body-path: zanadir.md
      edit-mode: replace
```

A pull request from a fork gets a read-only token, so the comment step cannot
post. Guard it with
`if: github.event.pull_request.head.repo.full_name == github.repository`
rather than reaching for `pull_request_target`, which would run your workflow
with write access to a fork's code.

## Coverage Score

Every scan is summarised as a coverage score: the categories that apply to the
repository, minus the ones still uncovered.

Three rules keep the number honest:

- **Excluded categories leave the denominator.** A repository is not marked
  down for a category it has declared irrelevant with `--excluded-categories`.
- **So do categories with nothing to scan.** A repository with no Terraform,
  Helm chart, Kubernetes manifest or Dockerfile is not told to add Checkov,
  and is scored out of ten rather than eleven. The scan says which:

  ```
  IaC Security is not applicable and is out of the score: nothing in this
  repository needs it.
  ```

  Three categories are ruled out this way. **IaC Security** needs
  infrastructure to scan, and the detection is deliberately broad — a
  directory called `infra`, `k8s` or `charts` is enough to keep it.
  **Workflow Security** needs GitHub Actions or GitLab CI, the formats its
  tools read. A GitLab project is pointed at glsec or poutine, a GitHub one at
  zizmor, actionlint, Scorecard, poutine or Harden-Runner, and a CircleCI-only
  repository is not scored on it. **Agent Skill Security** needs a `SKILL.md` outside
  dependency and test directories; it is credited for Cisco Skill Scanner,
  SkillSpector, Snyk Agent Scan or Ironheights run in CI. To check the skills
  themselves, see [`zanadir skills`](#zanadir-skills).

  The rest apply to any codebase, and the ones that arguably do not — load
  testing a library, an SBOM for something that ships nothing — cannot be told
  apart from the ones that do, so guessing would rule out categories a
  repository does need.
- **Baseline-accepted gaps still count as uncovered.** A baseline records that
  a gap is tolerated, not that it was closed. A score that rose because someone
  committed a file would measure nothing.

### README Badge

`--badge` writes the score as a [shields.io endpoint][shields] file:

```sh
zanadir scan --dir . --badge zanadir-badge.json
```

```json
{
  "schemaVersion": 1,
  "label": "zanadir",
  "message": "10/11",
  "color": "green"
}
```

Publish that file from CI and point a badge at it. Put it on a branch of its
own rather than committing it to the default branch: a protected default
branch only takes changes through a pull request, so a workflow that pushes
the badge there is rejected.

```markdown
![zanadir](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/OWNER/REPO/badges/zanadir-badge.json)
```

A job that keeps it current on every push to the default branch, publishing
to a `badges` branch it creates on the first run:

```yaml
badge:
  if: github.event_name == 'push'
  runs-on: ubuntu-latest
  permissions:
    contents: write
  steps:
    - uses: actions/checkout@v7

    - name: Run zanadir
      run: zanadir scan --dir . --badge zanadir-badge.json

    - name: Publish the badge when it moved
      run: |
        set -euo pipefail
        cp zanadir-badge.json "$RUNNER_TEMP/zanadir-badge.json"
        rm -f zanadir-badge.json
        git config user.name github-actions
        git config user.email github-actions@github.com
        if git fetch --depth=1 origin badges 2>/dev/null; then
          git switch --discard-changes -C badges FETCH_HEAD
        else
          git switch --orphan badges
        fi
        cp "$RUNNER_TEMP/zanadir-badge.json" zanadir-badge.json
        git add zanadir-badge.json
        if git diff --cached --quiet; then exit 0; fi
        git commit -m "chore: update zanadir badge"
        git push origin badges
```

The `badges` branch holds that one file and nothing else. If a ruleset
covers every branch rather than only the default one, exclude `badges` from
it.

The colour tracks the score: green at 80% or above, yellow at 60%, orange at
40%, red below that, and bright green only at full coverage.

[shields]: https://shields.io/badges/endpoint-badge

## Effectiveness

Presence is not protection. A scanner wired up so it can never fail a build
leaves a repository worse off than one with no scanner at all, because
everybody believes the control is there. All of these used to report
**covered**:

```yaml
- uses: gitleaks/gitleaks-action@v2
  continue-on-error: true          # the job stays green whatever it finds
```

```yaml
on:
  schedule: [{cron: "0 3 * * *"}]  # nothing is blocked at merge time
```

```yaml
on:
  push: {branches: [main]}         # pull requests are never checked
```

A scan now grades each control it finds and leads with the ones that protect
less than their presence suggests, with the change that fixes each:

```
3 covered categories are weakened:
  Linter is partial (.github/workflows/pushonly.yml)
    Fix: run it on pull requests: add `pull_request` to the workflow's `on:`, or move the step to a workflow that has it.
  SCA is advisory (.github/workflows/nightly.yml)
    Fix: run it on pull requests: add `pull_request` to the workflow's `on:`, or move the step to a workflow that has it.
  Secrets Detection is advisory (.github/workflows/ci.yml)
    Fix: remove `continue-on-error: true` from the step.
```

The SARIF result for a weakened control carries the same fix in its message,
so a code scanning alert says what to change.

| Verdict | Meaning |
|---|---|
| `enforcing` | the control can fail the build on the path that gates a change |
| `partial` | it can fail a build, but not on that path, or cannot check everything it should |
| `advisory` | it runs, and cannot block anything |
| `unknown` | the configuration cannot be read well enough to say |

A `pull_request` trigger gates only if it runs on the change itself and on
pull requests to the default branch. `types: [closed]` runs after the merge,
so it grades like a push. A `branches:` or `branches-ignore:` filter that
leaves out the default branch makes the control `unknown`. The default branch
is set outside the repository: zanadir reads it from the checkout's
`origin/HEAD`, which `git clone` sets, from GitHub with `--repo` or
`--required-checks`. Where none of those has it, as in most CI checkouts,
`main`, `master`, `trunk` and `develop` stand in for it, or whichever of them
the filter names.

Supply Chain is graded against a different path. An SBOM, a signature or a
provenance attestation describes what ships rather than looking for something
to block, so it belongs where the artifact is published: running on a release,
a push, a tag, a pull request or a workflow chained after one is `enforcing`.
A manual run may be the release itself, which the file cannot tell, so it is
`unknown`. Only a schedule, detached from anything that ships, is `advisory`,
and `continue-on-error` is `advisory` here as everywhere: a signing step that
can fail silently publishes unsigned artifacts.

A build file can also turn a check's failure off, so zanadir reads Surefire's
`testFailureIgnore` (or `maven.test.failure.ignore`) for the Maven commands a
step runs. A control is `advisory` when no module the command checks can fail
the build, `partial` when only some can, and `unknown` when it cannot tell: a
setting under a profile that may not be active, or a Failsafe that still fails
the build. A module whose `pom.xml` cannot be read does not make it `unknown` on
its own:

```
  Unit Tests is partial (.github/workflows/ci.yml): core/pom.xml sets `<testFailureIgnore>true</testFailureIgnore>`, so test failures in 1 of 2 modules do not fail the build
```

It reads `pom.xml` from the step's working directory down. Parents above it are
not read. When `make -C` or another wrapper runs Maven in another directory, its
POMs are read only if the wrapper is the whole step. A command with `-am`, `-amd`, `-rf` or `-r` is left as it is graded,
since the modules it builds cannot be told.

SCA is also held to the repository's detected ecosystems. If an enforcing
language-specific scanner leaves another detected language without an enforcing
SCA check, the category is `partial`, with the gap explained:

```
  SCA is partial (.github/workflows/ci.yml): govulncheck checks only Go; Python dependencies detected from repository manifests have no enforcing SCA check
```

This uses the same root and immediate-subdirectory manifests and directory
skips as [language detection](#language-aware-suggestions), including a
`package.json` used only for tooling. Manifest contents are not inspected,
except that a `pyproject.toml` declaring no dependencies (one that only
configures a linter, say) names no Python packages to scan.
Enforcing tools combine their ecosystem coverage: a Go scanner and a Python
scanner can cover both languages together. An enforcing multi-ecosystem scanner
continues to cover them, while advisory dependency bots do not close a gap.
Only the category verdict changes; individual tool grades stay as reported.
Existing reasons for weakened controls still apply.

A dependency scanner also looks packages up
by name and version, so one that `uv.lock` or `package-lock.json` installs from
a git repository or a direct URL is invisible to every scanner, and an
enforcing SCA control in a repository with such a package is `partial`, with
the packages named:

```
  SCA is partial (.github/workflows/ci.yml): uv.lock installs en-core-web-sm from a git or URL source, which no dependency scanner can look up
```

A registry other than PyPI or npm's does not count, since a mirror or proxy
serves their packages under the same names, and `path`, `directory`,
`editable`, `file:` and linked sources are the repository's own code. Only the
lockfiles at the repository root are read.

SAST is held to the detected languages too, more loosely. A CodeQL run whose
`languages` (or `--language`) names none of them, among those CodeQL analyses,
is `partial`:

```
  SAST is partial (.github/workflows/codeql.yml): CodeQL analyses only actions, python; the Java, Rust code detected from repository manifests is not scanned
```

One analysed language is enough, since a manifest can be there only for
tooling. A language CodeQL can't analyse, such as PHP, doesn't count against
it, and one zanadir doesn't detect (`c-cpp`, `swift`) or can't read (a matrix
expression) counts as covering the code. Kotlin's Gradle build is detected as
Java, which `java-kotlin` covers.

A weakened control does not fail a scan unless you ask it to. `--enforce` and
`--fail-on` act only on categories with no tooling; `--fail-on-weakened` is
what turns a weak control into a failure:

```sh
zanadir scan --dir . --fail-on-weakened
```

```
Enforcement failed: controls that cannot fail a build: Secrets Detection (advisory)
```

The two are independent. `--enforce` on its own still ignores weakened
controls, so upgrading does not start failing builds that passed before.
`--fail-on` narrows both.

A baseline accepts a weakness **at the verdict it had when accepted**:

```yaml
version: 1
categories:
  - Performance Testing
weakened:
    Secrets Detection: partial
```

So accepting `partial` does not also accept it becoming `advisory` later. If
the control gets worse than its recorded verdict, the scan fails again.
`--write-baseline` records the verdicts for you.

Some of this is generic. `continue-on-error` defeats any control, and so do
its shell spellings: `gitleaks detect || true`, `|| echo failed`, and running
the tool as the condition of an `if` or a `!`. A `|| exit 1` that fails again
is fine. So does a workflow that only runs on a schedule. `bash check.sh || true`
throws away the script's exit status, so every tool in the script is advisory,
even when the script itself ends in `exit 1`. The rest is specific
to one tool, and a rule can say so:

```yaml
  - id: "tfsec-rule"
    regex: "(?i)\\btfsec\\b"
    weakenedWhen:
      - runMatches: "--soft-fail\\b"
        verdict: "advisory"
      - input: "soft_fail"
        equals: "true"
        verdict: "advisory"
```

A check is either a regex over the step's shell command or one action input
compared to a value - deliberately not an expression language. Covered today:
`gitleaks --exit-code 0`, `tfsec` and `checkov` `--soft-fail` /
`soft_fail: true`, and `anchore/scan-action` with `fail-build: false`.

Some tools are the other way round: they exit 0 on findings unless told to
fail. `trivy` without `--exit-code 1` (including `trivy-action` without
`exit-code`), `grype` without `--fail-on`, `kubescape` without a severity or compliance
threshold (its old `--fail-threshold` is ignored by current releases, so it is
`unknown`),
`semgrep scan` without `--error` and `trufflehog` without `--fail` only report,
so they are `advisory`. When the repository has a config file the tool reads
by default, such as `trivy.yaml` or `.grype.yaml`, or the step names one with
`--config`, the file may set it, and the control is `unknown`:

```yaml
    exitsZeroUnless:
      runMatches: "--fail-on\\b"          # what makes it fail
      unknownWhen: "--config\\b"          # what may, out of sight
      configFiles: [".grype.yaml"]        # read from the repository by default
```

For actions that take flags through an input, `exitsZeroUnless` can name it.
The flawfinder action, for example, uses:

```yaml
    exitsZeroUnless:
      input: "arguments"
      runMatches: "--error-level\\b"
```

Matched shell commands are checked first. If none match and the step matches
by its action, the named input is checked instead. Flawfinder with missing or
empty `arguments`, or with only `--sarif ./`, is `advisory`; `--error-level=4`
lets the normal triggers decide its grade. An input set by an expression such
as `${{ inputs.args }}` is `unknown`, even if the expression mentions the flag.

zanadir cannot see an exit code set in a workflow's `env:`, such as
`TRIVY_EXIT_CODE`, so such a step reads as `advisory`.

Two deliberate silences. An `if:` condition is not interpreted, because it
can reference arbitrary context and reading one wrong is worse than admitting
it cannot be read - the control is reported `unknown` instead. The exception
is one that skips nothing, or only a bot: `always()`, `success()`,
`!cancelled()` and comparisons such as `github.actor != 'dependabot[bot]'`,
alone or joined by `&&`, grade as if there were no `if:`. So does a retry: a
step that runs the same tool as an earlier `continue-on-error` step, with
`if: steps.<id>.outcome == 'failure'`, is graded with it as one control, whose
last attempt has to be able to fail. And a category is
judged by its strongest control, so one properly wired scanner keeps the
category quiet however many weak ones sit beside it.

### Required checks

A scanner can run on every pull request and still block nothing, because its
check is not required to merge. That lives in the repository's rulesets and
branch protection, not its files, so it is opt-in:

```sh
zanadir scan --dir . --required-checks
zanadir scan --repo owner/name --required-checks
```

zanadir reads the default branch's required checks from GitHub (public
repositories need no token; `GITHUB_TOKEN` or `GH_TOKEN` is used if set). A
GitHub Actions control that would be `enforcing` stays so only when its job's
check is required, matrix (`build (ubuntu-latest)`) and reusable-workflow
(`codeql / Analyze`) names included; otherwise it is `partial`. A ruleset
that blocks merges on a tool's code scanning alerts counts too: a scanner that
runs on every pull request and uploads to code scanning is `enforcing` even
when its own step only reports, such as `trivy-action` writing SARIF without
`exit-code`:

```
2 covered categories are weakened:
  SAST is partial (.github/workflows/codeql.yml): its check is not required to merge
    Fix: require the `Analyze` check in the default branch's ruleset or branch protection.
  Secrets Detection is partial (.github/workflows/secrets.yml): its check is not required to merge
    Fix: require the `gitleaks` check in the default branch's ruleset or branch protection.

Merge settings for main:
  Required to merge: build (ubuntu-latest), build (macos-latest).
  Problem: ruleset "checks must pass" requires "Run tests" but applies to no branch.
```

It also names settings that look like protection and are not: a ruleset that
requires checks but targets no branch or only evaluates, and a required
GitHub Actions check that no workflow job reports. Checks other apps report,
such as DCO, are never judged. If the settings cannot be read, the scan warns
and grades without them. Only GitHub is read; on other platforms the merge
settings are still outside what zanadir can see.

### Controls declared outside the pipeline

Dependabot and Renovate are detected from their configuration -
`.github/dependabot.yml`, `renovate.json` and the other names Renovate
accepts - not from a CI job, because that is not where they live.
Remote scans also detect Dependabot security updates enabled in GitHub's
settings without a configuration file. When a Dependabot configuration exists,
it remains the source of truth. Dependabot alerts alone do not count.

They are graded `advisory`. Both run on the forge's own schedule and open pull
requests; neither can fail a build. So a repository whose only dependency
control is Dependabot is reported as covered **and** weakened, which is a more
useful answer than either "you have no SCA" or "you are covered":

```
1 covered category is weakened:
  SCA is advisory (.github/dependabot.yml)
    Fix: add a scanner that runs on pull requests: Dependabot proposes updates but cannot block a merge.
```

### Platform coverage

GitHub Actions is graded in full. GitLab CI is graded for the two signals that
are unambiguous there - `allow_failure: true`, which is `continue-on-error`
under another name, and `when: manual`, a job that only runs when somebody
asks.

GitLab's `include:` is followed. A local file (`local:` or a bare path,
wildcards allowed) is read as more of the same configuration. GitLab's own
templates and CI/CD components cannot be read from the repository, so they are
recognised by name: `Jobs/SAST.gitlab-ci.yml` or
`components/sast/sast@...` counts as SAST, and likewise for Secret Detection,
Dependency and Container Scanning, SAST-IaC, License Scanning, Code Quality and
the performance-testing templates. A `project:` or `remote:` include is
skipped. A job zanadir cannot read is skipped rather than failing the scan.

GitLab's `rules:`, `only:` and `except:` are deliberately not interpreted.
Whether a branch pipeline gates a merge depends on a project setting that is
not in the repository, so reading them would be guessing. A GitLab job with
neither weakening field is reported `unknown`, which says nothing rather than
something wrong. CircleCI has no equivalent signal and is not graded.

Bitbucket Pipelines splits its file by trigger, so most of it is graded:

| Where the tool runs | Verdict |
| --- | --- |
| `pull-requests:` | `enforcing` |
| `branches:` for one named branch, such as `main` | `partial` - it runs after the merge |
| `tags:`, `custom:`, or a step or stage with `trigger: manual` | `advisory` |
| `after-script:` | `advisory` - a failing after-script does not fail the step |
| `default:`, or a wildcard branch pattern | `unknown` |

`default:` also runs on a pull request's source branch, and whether that build
blocks the merge is a merge check configured outside the repository, so it is
left `unknown` for the same reason as GitLab's branch pipelines. Pipes are read
like GitHub actions: `pipe: snyk/snyk-scan` counts as Snyk, and
`DONT_BREAK_BUILD: "true"` grades it `advisory`.

A Jenkinsfile (and variants beside it such as `Jenkinsfile.release`) is read
as Groovy tokens, not run. `sh`, `bat` and `powershell` steps are read like
`run:`, and other steps such as `snykSecurity`, `dependencyCheck`,
`withSonarQubeEnv` or `junit` like actions, with their named arguments as
inputs. Which branches and pull requests build is configured on the Jenkins
job, not in the file, so a control is `unknown` unless the file itself
weakens it:

| In the Jenkinsfile | Verdict |
| --- | --- |
| inside `catchError(buildResult: 'SUCCESS')` or `buildResult: null` | `advisory` - the build stays green |
| a step option such as `snykSecurity(failOnIssues: false)` or `waitForQualityGate abortPipeline: false` | `advisory` |
| inside `when { }`, `if`, `warnError` or `catchError(buildResult: 'UNSTABLE')`, or `sh(returnStatus: true)` | `unknown` |

A shared-library step configured only by assignments, such as
`mavenBuild { dependencyCheck = 'enabled' }`, cannot be read.

Azure Pipelines is read from `azure-pipelines.yml` (or `.yaml`) at the
repository root, following `template:` and `extends:` references to files in
the same repository. A template in another repository (`path@alias`) or one
named by an expression cannot be read and is skipped.

| Where the tool runs | Verdict |
| --- | --- |
| a pipeline whose `pr:` names branches | `enforcing` |
| `continueOnError: true` on the step or its job | `advisory` |
| `trigger: none`, `pr: none` and only `schedules:` | `advisory` |
| any `condition:` other than `succeeded()` or `always()` | `unknown` |
| a pipeline with no `pr:` | `unknown` |

With no `pr:`, an Azure Repos pull request is validated by a branch policy
outside the repository, so the file cannot say whether the pipeline gates it.
`succeeded()` is ignored because it is the default every step already has, and
`always()` because it never skips one. A step with `enabled: false` never runs
and counts for nothing. Tasks are read like actions, with `inputs:` as their
inputs, so `SnykSecurityScan` with `failOnIssues: false` grades `advisory`.

In SARIF a weakened control is a `note`, pointing at the file that produced
the verdict, while a missing category stays a `warning`.

## Language-Aware Suggestions

Zanadir detects which languages a repository uses and suggests only tools that
apply to it — a Go project is not offered ESLint, and a JavaScript project is
not offered Pylint. Tools that work regardless of ecosystem (Trivy, Gitleaks,
Codecov, and so on) are always suggested.

Detection is based on dependency manifests in the repository root and its
immediate subdirectories, so common monorepo layouts work:

| Language   | Detected from                                              |
|------------|------------------------------------------------------------|
| Go         | `go.mod`                                                   |
| Python     | `requirements.txt`, `pyproject.toml`, `setup.py`, `Pipfile` |
| JavaScript | `package.json`                                             |
| Ruby       | `Gemfile`, `*.gemspec`                                     |
| Java       | `pom.xml`, `build.gradle`, `build.gradle.kts`              |
| Rust       | `Cargo.toml`                                               |
| PHP        | `composer.json`                                            |
| C#         | `*.csproj`, `*.sln`                                        |

`node_modules`, `vendor` and other dependency directories are skipped, since
their manifests describe code the project did not write. With no manifest,
source files at the same depth are used instead (`.py`, `.js`, `.ts`, `.go`,
`.rb`, `.java`, `.rs`, `.php`, `.cs`) to pick suggestions; they never count
for dependency scanning or for grading which languages CodeQL analyses. If
no language is recognised, every tool is suggested, and `fix` skips tools
for a single language, reporting the category as a gap when nothing else
fits.

### Advanced Usage

#### Exclude Specific Categories

Skip certain categories during analysis:

```sh
zanadir scan --dir . --excluded-categories "SCA,Secrets Detection"
```

Category names must match the list above. An unrecognized name is rejected with
an error rather than being silently ignored.

#### Enforce Mode

Zanadir provides an `--enforce` flag to ensure that all CI/CD suggestions are fulfilled. If any suggestion is not met, the CI pipeline will fail. This helps enforce security best practices and compliance in automated workflows.

```sh
zanadir scan --dir . --enforce
```

The category that failed the build is printed to stderr:

```
Enforcement failed: uncovered categories: SCA, Secrets Detection
```

Exit codes: `0` when the scan passes, `1` when enforcement fails or the scan
cannot run (an unreadable directory or configuration), and `2` for a command
line zanadir does not understand, such as a mistyped flag. A typo therefore
fails the build instead of passing it with nothing enforced.

#### Failing on Specific Categories

`--enforce` is all-or-nothing, which makes it hard to adopt on an existing
repository: a single uncovered category fails every build. Use `--fail-on` to
enforce only the categories you care about, while the rest stay informational:

```sh
zanadir scan --dir . --fail-on "SCA,Secrets Detection"
```

`--fail-on` implies enforcement, so `--enforce` is not needed alongside it.
Category names are matched case-insensitively.

#### Baseline

A baseline records the gaps a repository knowingly accepts. Those categories
are still reported, but they no longer fail a scan — so enforcement can be
switched on before everything is fixed, and only *new* gaps break the build.

Generate one from the current state:

```sh
zanadir scan --dir . --write-baseline
```

This writes `.zanadir-baseline.yaml` (override with `--baseline <path>`) and
exits successfully:

```yaml
# zanadir baseline: categories that are uncovered but accepted.
# These are still reported; they just do not fail a scan.
# Regenerate with: zanadir scan --dir . --write-baseline
version: 1
categories:
    - Coverage
    - Performance Testing
```

Then enforce against it. The scan passes while the repository's gaps match the
baseline, and fails as soon as a new one appears:

```sh
zanadir scan --dir . --enforce --baseline .zanadir-baseline.yaml
```

Commit the baseline so the accepted gaps are reviewable, and shrink it over
time.

#### Debug Mode

Get detailed logging information:

```sh
zanadir scan --dir . --debug
```

#### Config File

`--config` (`-c`) reads flag values from a YAML file, so a team stops
repeating them on every invocation. Each key is the name of the flag it sets:

```yaml
# .zanadir.yml
excluded-categories: [Performance Testing]
enforce: true
fail-on-weakened: true
required-checks: true
baseline: .zanadir-baseline.yaml
badge: zanadir-badge.json
output: markdown
```

```sh
zanadir scan --dir . -c .zanadir.yml
zanadir scan --dir . -c .zanadir.yml --output json   # the command line wins
```

- A flag given on the command line overrides the same key in the file.
- An unknown key is an error, so a misspelt `exclude-categories` fails the
  scan instead of silently scanning without the exclusion.
- Relative paths (`baseline`, `badge`, `output-file`) are resolved against the
  directory holding the config file, not the directory you run from.
- `zanadir fix -c` reads the same file and uses only `excluded-categories` and
  `debug`.
- `dir` and `write-baseline` stay on the command line: one says what to scan,
  the other is a one-off action rather than a setting.

#### Custom Rules

zanadir only recognises the tools in its catalogue, so an in-house scanner
reads as a missing category. Teach it with `rules:` in the config file, in the
same shape as the [built-in rules](rules/storage):

```yaml
rules:
  - id: acme-scan
    name: Acme Scan             # optional: the tool the report names; without it, the matched text
    applyOn: [Job.Run]          # Artifact.Name, Job.Name, Job.Package, Job.Run, Job.Env
    categories: [SAST]
    regex: '\bacme-scan\b'
    unless: '--list-rules'      # optional: a match that does not count, e.g. a command that does not scan
    weakenedWhen:               # optional: configurations that cannot fail a build
      - runMatches: '--report-only'
        verdict: advisory       # advisory or partial
    exitsZeroUnless:            # optional, for a tool that only reports by default
      runMatches: '--fail'      # the flag that makes it fail (or never: true when it can never fail)
      failWith: '--fail'        # optional: what fix tells users to add; runMatches must match it
    noPullRequests: true        # optional: the tool does not support pull request runs, so fix suggests none
      hookRewrites: true        # optional: a formatter that rewrites files; run by a pre-commit hook, it fails
```

A custom SCA rule can declare which ecosystems it checks:

```yaml
rules:
  - id: acme-go-audit
    name: Acme Go Audit
    applyOn: [Job.Run]
    categories: [SCA]
    regex: '\bacme-go-audit\b'
    ecosystems: [Go]
```

`ecosystems` accepts the canonical names `Go`, `Python`, `JavaScript`, `Ruby`,
`Java`, `Rust`, `PHP` and `C#`. Omitting it or setting an empty list leaves
coverage unrestricted. It affects SCA coverage only; other categories keep
their existing behavior.

A rule for a tool that takes `--language=a,b` can map each name to the
canonical languages it analyses, as the CodeQL rule does. A run that names
none of the repository's languages that the map covers is `partial`; a name
the map leaves out counts as covering the code, and an empty list
(`actions: []`) as covering none of it:

```yaml
    languages:
      actions: []
      java-kotlin: [Java]
      python: [Python]
```

A rule that also matches on `Artifact.Name` can take `unlessPackage`, a regex
over the workflow's actions: when one matches, the workflow's steps decide and
its name does not count (`unlessPackage: '^acme/scan-action'`).

Set `preferExpansion: true` on a `Job.Run` rule for a wrapper such as
`turbo run test`. When an expanded command matches another command rule in
the same category, the expanded commands supply the evidence for that
invocation. If no expanded command matches, the wrapper can still count.
The option defaults to `false`.

An `exitsZeroUnless` with `input` requires `Job.Package` in `applyOn`; it may
also include `Job.Run` to grade direct commands. Without `input` or `never`, it
requires `Job.Run`. The `runMatches` regex is required unless `never: true` is
set: `never: true` works on `Job.Run` and `Job.Package`, and takes no
`runMatches`, `input`, `unknownWhen`, `configFiles`, `hookRewrites` or
`failWith`.
`separateStep: true` marks an `input` that runs the check instead of the scan,
as FOSSA's `run-tests` does: fix then suggests a second step with
`failWith` as the input's value. It needs `input` and `failWith`.

A command's executable is matched by its unquoted basename: `"$RUNNER_TEMP/grant" check`
is recognised as `grant check`. Arguments keep their quoting, and the original
command is retained as evidence. Custom command rules use the same normalization.

Custom rules add to the catalogue and never replace a built-in rule, so an
`id` that is already taken is an error, as is a regex that does not compile or
an unknown category. A rule that matches counts as coverage and is graded like
any other, so `--fail-on-weakened` catches `acme-scan --report-only` too.
`zanadir fix` uses the same rules to decide what is uncovered.

#### Complete Example

```sh
# Scan with all options
zanadir scan \
  --dir /path/to/repo \
  --output json \
  --excluded-categories "Linter" \
  --enforce \
  --debug
```

## `zanadir fix`

A scan tells you what is missing. `fix` prints the configuration to add:

```sh
zanadir fix --dir .
```

```
Infrastructure as Code Security is not covered. Add to .github/workflows/security.yml:

  - name: Scan infrastructure as code
    uses: bridgecrewio/checkov-action@v12
    with:
      directory: .

  https://github.com/bridgecrewio/checkov
```

It prints only; no file is touched. The CI platform is detected from the
repository, and snippets are emitted for GitHub Actions, GitLab CI, Bitbucket Pipelines, Azure Pipelines or Jenkins
accordingly.

Not every suggested tool has a template, and some templates need a file the
repository may not have: the end-of-life check builds an image from a
`Dockerfile`, the load test runs a `load-test.js` written for the service,
ESLint needs a `package.json`, and go-test-coverage, GolangCI-Lint and gosec
need a `go.mod`.
`fix` emits nothing half-right. A category it cannot fill is listed at the end
with the reason, and with the exclusion to use when the category does not
apply:

```
Not covered, with no snippet that fits:
  End-of-Life Package Checkers: Trivy checks a container image, and there is no Dockerfile at the repository root to build one. If it does not apply here, exclude it with -e "End Of Life".
```

### Repairing weakened controls

A covered category whose tool cannot fail the build (see
[Effectiveness](#effectiveness)) gets the smallest change that would let it:

```
Covered, but cannot fully fail the build:
  SCA (advisory, .github/workflows/ci.yml): add `--exit-code 1` to the Trivy command.
  Secrets Detection (advisory, .github/workflows/ci.yml): remove `continue-on-error: true` from the step.
  Linter (partial, .github/workflows/lint.yml): run it on pull requests: add `pull_request` to the workflow's `on:`, or move the step to a workflow that has it.
```

The repair follows what weakened the control: a missing fail flag (taken from
the rule's `failWith`), a flag or input that turns failing off, a
`continue-on-error` or its equivalent on each platform, an `|| true`, a manual
job, a workflow that never runs on pull requests, or, with
`--required-checks`, a check that is not required to merge. When no single
change would do, such as a scanner that cannot fail at all, the reason is
printed instead. Repairs are printed only, with `--write` as well: zanadir
never edits an existing workflow.

Coverage snippets set a floor the test run enforces itself
(`pytest --cov-fail-under`, `go-test-coverage`), with no account or token;
set it to today's coverage. Templates live in `fixer/templates.yaml` and pin
every action to a commit with its release in a comment, so the generated
workflow passes zizmor; images, packages and binaries are pinned to a release.
Adding one is a self-contained contribution.

### Generating a workflow

`--write` generates a standalone `.github/workflows/zanadir-suggested.yml`
instead of printing:

```sh
zanadir fix --dir . --write
```

```
Wrote .github/workflows/zanadir-suggested.yml (9 categories).
It runs as its own job, so it repeats checkout and adds a check to pull requests.
```

The categories it could not fill are listed after that, and in a comment at
the top of the file.

Existing workflows are never edited, so nothing you wrote can be damaged; the
worst case is a file you delete. Re-running overwrites the generated file and
produces the same result, and zanadir refuses to overwrite a file at that path
that it did not generate.

That standalone job is the trade-off: it repeats checkout and adds its own
entry to the checks list, which is noisier than adding the steps to a job you
already have. Move them into your own workflow whenever you prefer.

`--write` currently generates GitHub Actions only. On other platforms, run
without it and paste the snippets.

`--excluded-categories` works as it does for `scan`.

## `zanadir skills`

Agent skills (`SKILL.md` files for Claude Code, Codex and other agents) fail
quietly: a vague description never triggers, a linked script was deleted, two
skills compete for the same requests. `skills` finds every `SKILL.md` in a
checkout, or in a GitHub repository without cloning it, and reports them:

```sh
zanadir skills --dir .
zanadir skills --repo github.com/owner/name
zanadir skills --home   # your own skills, which agents load in every project
```

```
Found 3 skills: .claude/skills/deploy, .claude/skills/review, plugins/acme/skills/db-migrate

Quality
  ! .claude/skills/deploy/SKILL.md:3  description says what the skill does but not when to use it; add a "Use when ..." sentence  [description-no-trigger]
  ✗ plugins/acme/skills/db-migrate/SKILL.md:41  links scripts/rollback.sh, which does not exist  [missing-reference]

Safety
  ! .claude/skills/review/scripts/setup.sh:4  downloads a script and pipes it straight into a shell  [pipe-to-shell]

1 error, 2 warnings
```

| Rule | Severity | Finds |
|---|---|---|
| `frontmatter-invalid` | error | frontmatter that is not valid YAML |
| `missing-reference` | error | a link to a file in the repository that does not exist |
| `hidden-unicode` | error | bidirectional overrides or tag characters, which can hide text from a reviewer; a warning for zero-width characters in `SKILL.md` |
| `frontmatter-missing`, `name-missing`, `description-missing` | warning | no frontmatter, name or description |
| `name-format`, `name-mismatch` | warning | a name that is not lowercase-hyphenated, or does not match its directory |
| `description-short`, `description-long` | warning | under 40 characters, or over the 1,024 the Agent Skills specification allows |
| `description-no-trigger` | warning | a description that says what, never when ("Use when ...") |
| `description-overlap` | warning | two skills in one skills directory whose descriptions share most of their words |
| `body-long` | warning | a `SKILL.md` over 500 lines, which loads whole every time |
| `bash-unrestricted` | warning | `allowed-tools` granting every shell command |
| `pipe-to-shell`, `skip-approvals` | warning | `curl \| sh`, or running the agent without approvals or its sandbox, in `SKILL.md` or a script |

The safety rules are shallow on purpose and read only what the agent follows
or runs, not reference documents that describe a risky pattern. For a security
audit of a skill, use [SkillSpector](https://github.com/nvidia/skillspector).

`--output json` gives the findings to other tools, `--output sarif` to GitHub
code scanning, and `--output markdown` to a pull request comment; `--enforce`
exits non-zero when any error is found. The SARIF has its own code scanning
category, `zanadir/skills/`, so uploading it does not replace a scan's
results. The Markdown lists errors first, at most 50 findings, and starts with
`<!-- zanadir-skills-report -->` so a workflow can update its last comment.

`--home` checks the skills agents load for you in every project:
`~/.claude/skills` (or `$CLAUDE_CONFIG_DIR/skills`) and enabled user-scoped
Claude Code plugins from `installed_plugins.json` (under `~/.claude/plugins`,
`$CLAUDE_CONFIG_DIR/plugins`, or `$CLAUDE_CODE_PLUGIN_CACHE_DIR`, shown as
`plugin <name>@<marketplace>/skills/...`), `~/.agents/skills` and
`~/.codex/skills` for Codex, and `~/.cursor/skills` for Cursor, which reads the
others too. A skill folder that is a symlink is read where it points, as the
agents do, and a skill reached from two places is checked once. Dependency,
test and `.git` directories are skipped. `--repo` fetches only the skill
directories' files, as `scan --repo` fetches only CI files, and needs GitHub's
file list to find them: a repository too large for one listing has to be cloned
and checked with `--dir`.

## Contributors

Feedback, issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md).
