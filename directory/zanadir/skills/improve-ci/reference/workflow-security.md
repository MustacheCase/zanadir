# Workflow Security

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools that check the pipeline definition itself - unpinned actions, over-broad token permissions, script injection through untrusted input - rather than the code it builds.

## Recognised tools

### actionlint

- Rule `actionlint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `actionlint`, `hysd/actionlint`, `eviewdog/action-actionlint`
- Matches:

  ```regex
  (?i)\bactionlint\b|rhysd/actionlint|reviewdog/action-actionlint
  ```

### pinact

- Rule `pinact-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `pinact`
- Matches:

  ```regex
  (?i)(?:^|[^\w-])pinact\s+run(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?i)(?:^|\s)--(?:check|diff|fix=false)(?:\s|$)
  ```
- To make it fail the build, add `--check`.

### zizmor

- Rule `zizmor-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `zizmor`
- Matches:

  ```regex
  (?i)\bzizmor\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)^zizmorcore/zizmor-action$
  ```
- Not counted from a workflow name when the workflow has a step using:

  ```regex
  (?i)^zizmorcore/zizmor-action$
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --format[= ]+[\x22\x27]?sarif\b|--no-exit-codes\b
  ```

### zizmor

- Rule `zizmor-action-rule`, matched against an action or image a step uses.
- Grep for: `zizmorcore/zizmor-action`
- Matches:

  ```regex
  (?i)^zizmorcore/zizmor-action$
  ```
- Fails the build only when its `advanced-security` input matches; otherwise advisory:

  ```regex
  (?i)^false$
  ```
- To make it fail the build, add `false`.

### glsec

- Rule `glsec-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `glsec`, `hcr.io/glsec/glsec`, `lsec-io/glsec/glsec`
- Matches:

  ```regex
  (?i)(?:^|[\s/])glsec(?:\s|$)|ghcr\.io/glsec/glsec(?:[:@\s]|$)|glsec-io/glsec/glsec(?:-code-quality)?(?:@|$)
  ```

### poutine

- Rule `poutine-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `boostsecurityio/poutine`, `analyze_`
- Matches:

  ```regex
  (?i)\bboostsecurityio/poutine\b|\bpoutine\b[^\n]*\banalyze_(?:local|repo|org)\b
  ```

### OpenSSF Scorecard

- Rule `scorecard-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `ossf/scorecard-action`, `scorecard`
- Matches:

  ```regex
  (?i)ossf/scorecard-action|\bscorecard\b
  ```
- Doesn't support pull request runs.

### CodeQL

- Rule `codeql-actions-rule`, matched against a run command.
- Grep for: `--language`
- Matches:

  ```regex
  (?i)\bcodeql\s+database\s+create\b[^\n]*--language[= ](?:[\w+-]+,)*actions\b
  ```

### Harden-Runner

- Rule `harden-runner-rule`, matched against an action or image a step uses.
- Grep for: `step-security/harden-runner`
- Matches:

  ```regex
  (?i)^step-security/harden-runner$
  ```
- Advisory when its `egress-policy` input is `audit`.

### Cimon

- Rule `cimon-rule`, matched against an action or image a step uses.
- Grep for: `cycodelabs/cimon-action`
- Matches:

  ```regex
  (?i)^cycodelabs/cimon-action$
  ```
- Fails the build only when its `prevent` input matches; otherwise advisory:

  ```regex
  (?i)^true$
  ```
- To make it fail the build, add `true`.

### ghalint

- Rule `ghalint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `ghalint`
- Matches:

  ```regex
  (?i)\bghalint\s+(?:run|run-action|act)\b
  ```

### Plumber

- Rule `plumber-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `getplumber/plumber`, `plumber`
- Matches:

  ```regex
  (?i)^getplumber/plumber$|(?:^|[\s/])plumber\s+analyze(?:\s|$)
  ```
- Advisory when its `soft-fail` input is `true`.
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--no-controls(?:[\s=]|$)
  ```

## Suggested when the category has no tooling

- [zizmor](https://github.com/zizmorcore/zizmor): Finds security problems in GitHub Actions workflows: unpinned actions, dangerous triggers, template injection and excessive permissions.
- [actionlint](https://github.com/rhysd/actionlint): Static checker for GitHub Actions workflows, covering syntax, expressions, shell scripts in run steps and action input validity.
- [OpenSSF Scorecard](https://github.com/ossf/scorecard-action): Grades a repository against supply-chain practices including pinned dependencies, token permissions and branch protection.
- [glsec](https://github.com/glsec/glsec): Finds security problems in GitLab CI pipelines: mutable images and includes, script injection through branch names and commit messages, secrets in variables and unprotected deployments.
- [poutine](https://github.com/boostsecurityio/poutine): Finds vulnerabilities and misconfigurations in GitHub Actions and GitLab CI pipelines, such as injection from untrusted input, untrusted checkouts and unpinnable components.
