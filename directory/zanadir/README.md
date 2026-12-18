# zanadir plugin for Claude Code

[zanadir](https://github.com/MustacheCase/zanadir) checks a repository's CI
configuration (GitHub Actions, GitLab CI, CircleCI, Bitbucket Pipelines, Azure
Pipelines, Jenkins) for two problems: categories of checks with no tooling,
such as dependency scanning, secrets detection, SAST, linting, tests and
coverage, and checks that are present but wired so they can't fail a build,
for example behind `continue-on-error`, `|| true` or `--exit-code 0`. This
plugin brings zanadir's rules into Claude Code, so Claude can review your CI
and help close the gaps.

## What's in it

**The `improve-ci` skill** (`/zanadir:improve-ci`). Claude reads the
repository's CI files and the scripts they call, recognises the tools in them
with zanadir's rule catalogue, grades each one, and gives you a prioritised
list of changes. It asks which ones to apply before editing any file.

The catalogue ships with the skill as Markdown (`skills/improve-ci/reference/`),
generated from zanadir's rules: for each of its about 280 rules, the words and
regex that recognise it and what keeps it from failing a build. The grading
rules are in `skills/improve-ci/grading.md`.

## What it runs

Nothing. The skill reads files with Read, Glob, Grep and LS, which are the
only tools it pre-approves. Claude Code asks your approval before each edit.
The plugin contains no scripts, hooks or MCP servers.

For an exact, repeatable result, the skill tells you how to install the
zanadir CLI and run it yourself.

## What it sends or fetches

Nothing. The plugin reads the open project's files and has no network access
of its own, and zanadir's maintainers receive no data from it.

## License

MIT, like zanadir itself.
