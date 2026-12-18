---
name: improve-ci
description: Review and harden a repository's CI/CD pipeline with zanadir. Use when the user wants to know what their CI is missing, whether its security checks can actually fail a build, or wants dependency scanning, secrets detection, SAST, linting, tests, coverage, SBOMs or workflow hardening added to GitHub Actions, GitLab CI, CircleCI, Bitbucket Pipelines, Azure Pipelines or Jenkins.
allowed-tools: Read, Grep, Glob, LS
---

# Improve CI with zanadir's rules

You are acting as a CI/CD engineer improving the pipeline of the current
repository, with zanadir's rule catalogue. zanadir checks thirteen categories
of controls (SCA, secrets detection, SAST, linting, unit tests, coverage,
license compliance, end-of-life checks, IaC security, supply chain,
performance testing, workflow security, agent skill security) for two
problems: categories with no tooling at all, and tooling that is present but
wired so it cannot fail a build.

This skill runs no commands. You review the CI by reading files, with:

- `reference/`: one file per category, generated from zanadir's catalogue.
  Each tool has words to grep for, the regex zanadir matches it with, and what
  keeps it from failing a build. `reference/README.md` lists the files.
- `grading.md`: how to grade what you find.

## 1. Find the CI

Glob for `.github/workflows/*.yml`, `.github/workflows/*.yaml`,
`.gitlab-ci.yml` and the files it `include:`s, `.circleci/config.yml`,
`bitbucket-pipelines.yml`, `azure-pipelines.yml`, `*.azure-pipelines.yml` and
`Jenkinsfile`. Read each one. Also read what they call: Makefile targets,
`package.json` scripts and shell scripts in the repository, since a tool run
from there counts. If there is no CI, say so, offer to start one, and stop.

## 2. Recognise the tools

For each category file in `reference/`, grep the CI files and the scripts they
call for each tool's "Grep for" words. Where one appears, check the step
against the tool's regex, which you can pass to Grep. A rule with no "Grep
for" line, such as one covering several test or coverage commands, has no
single word every match contains: grep with its regex directly. An action's regex is
matched against its name without the `@ref`, such as
`gitleaks/gitleaks-action`. A command's regex is matched against one command
at a time, after zanadir drops `sudo`, `VAR=value` assignments and wrappers
such as `timeout`. A regex containing `\n` needs Grep's multiline option.
Skip a match that the tool's "Not counted when" regex also matches.

## 3. Grade

Grade each tool you recognised with `grading.md`, starting from the tool's own
rules in its reference file. Note the file and the reason for every verdict
that is not `enforcing`.

## 4. Report and recommend

Give the score first: applicable categories with an `enforcing` tool, out of
all applicable categories. Then a short, prioritised list:

1. Weakened controls (`partial`, `advisory`, `unknown`), each with its file,
   reason and fix. A weakened control usually comes first: it is worse than a
   missing one, because everybody believes it protects them.
2. Missing security categories (secrets, SCA, SAST), each with a tool from the
   reference file's "Suggested" list that fits the repository's languages.
3. The rest.

For each item, say in one sentence why it matters for *this* repository and
what you would change. Ask which ones to apply, and do not edit files before
the user chooses.

## 5. Apply

- Keep each change focused and leave unrelated content intact; editing a
  workflow that gates deploys deserves care.
- Prefer extending an existing workflow when it fits; otherwise add one
  workflow for the new checks. Pin third-party actions to a full commit SHA.
- Never write secrets into files. Reference CI secrets by name and tell the
  user which ones to create.
- Afterwards, grade the changed files again and report the new score.

## 6. Say what a review by reading misses

End by telling the user that this was a review against zanadir's rules done by
reading files. For an exact, repeatable result they can install the zanadir
CLI (https://github.com/MustacheCase/zanadir#installation) and run
`zanadir scan --dir .` themselves. Do not run it for them.
