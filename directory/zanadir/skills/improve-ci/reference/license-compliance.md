# License Compliance

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools for checking open-source license compliance and ensuring proper usage of dependencies.

## Recognised tools

### FOSSA

- Rule `fossa-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `fossa`
- Matches:

  ```regex
  (?i)\bfossa\b
  ```
- Fails the build only when its `run-tests` input matches; otherwise advisory:

  ```regex
  (?i)\bfossa\s+(?:container\s+)?test\b|^true$
  ```
- To make it fail the build, add `true`.

### LicenseFinder

- Rule `licensefinder-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `license`
- Matches:

  ```regex
  (?i)\blicense[-_]?finder\b
  ```

### Grant

- Rule `grant-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `anchore/grant`, `grant`
- Matches:

  ```regex
  (?i)\banchore/grant\b|\bgrant\s+(?:check|list)\b
  ```

### GitLab License Scanning

- Rule `gitlab-license-scanning-template-rule`, matched against an action or image a step uses.
- Grep for: `/license-scanning`
- Matches:

  ```regex
  (?i)^(?:jobs|security)/license-scanning(?:\.latest)?\.gitlab-ci\.yml$
  ```

### bouncer

- Rule `bouncer-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `bouncer`, `wagoodman/go-bouncer`
- Matches:

  ```regex
  (?i)\bbouncer\s+(?:check|list)\b|wagoodman/go-bouncer
  ```

### REUSE

- Rule `reuse-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `reuse`, `fsfe/reuse-action`
- Matches:

  ```regex
  (?i)\breuse\s+lint\b|fsfe/reuse-action
  ```

### SkyWalking Eyes

- Rule `skywalking-eyes-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `license-eye`, `apache/skywalking-eyes`
- Matches:

  ```regex
  (?im)^(?:go\s+tool\s+)?(?:\S*/)?license-eye(?:\s|$)|(?:^|[^\w.-])apache/skywalking-eyes(?:[/:@\s\x22\x27]|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)header\s+fix(?:\s|$)
  ```
- Advisory when its `mode` input is `fix`.
- Partial when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)dep(?:endency)?\s+resolve(?:\s|$)
  ```
- Partial when its `mode` input is `resolve`.

### license-checker

- Rule `license-checker-rule`, matched against a run command.
- Grep for: `license-checker`
- Matches:

  ```regex
  (?i)(?:^|[\s/])license-checker(?:-rseidelsohn)?(?:[\s@]|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)--(?:failOn|onlyAllow)(?:[= ]|$)
  ```
- To make it fail the build, add `--failOn <licenses>`.

### pip-licenses

- Rule `pip-licenses-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `pip-licenses`, `piplicenses`
- Matches:

  ```regex
  (?i)(?:^|[\s/])pip-licenses(?:[\s@:]|$)|(?:^|[\s/])(?:python[\d.]*|py)(?:\s+-\S+)*\s+-m\s+piplicenses(?:\s|$)
  ```
- Fails the build only when its `args` input matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--fa(?:i(?:l(?:-(?:on?)?)?)?)?|--a(?:l(?:l(?:o(?:w(?:-(?:o(?:n(?:ly?)?)?)?)?)?)?)?)?|-[sluad]*[FA]\S*)(?:[=\s\\x22\x27;&|)]|$)
  ```
- To make it fail the build, add `--fail-on <licenses>`.

### cargo-deny

- Rule `cargo-deny-licenses-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `cargo`, `embarkstudios/cargo-deny-action`
- Matches:

  ```regex
  (?i)\bcargo[\s-]deny\b[^\n]*\bcheck\b|embarkstudios/cargo-deny-action
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bcheck\s+(?:(?:advisories|bans|sources)\s*)+$
  ```

## Suggested when the category has no tooling

- [FOSSA](https://github.com/fossas/fossa-cli): An open-source license compliance and security scanner.
- [LicenseFinder](https://github.com/pivotal/LicenseFinder): A tool to gather and report on dependencies and their licenses.
- [Grant](https://github.com/anchore/grant): Search an SBOM for licenses and the packages they belong to.
