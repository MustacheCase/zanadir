# SAST

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools that analyse source code for security flaws such as injection, unsafe deserialisation and hardcoded credentials, before the code ever runs.

## Recognised tools

### Semgrep

- Rule `semgrep-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `semgrep`
- Matches:

  ```regex
  (?i)\bsemgrep\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)(?:^|\s)--(?:validate|test)(?:[\s=]|$)|\bsemgrep\s+(?:test|login|logout|lsp|publish|(?:)show|install-semgrep-pro)(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  \bsemgrep\s+ci\b|--error\b
  ```
- To make it fail the build, add `--error`.

### Opengrep

- Rule `opengrep-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `opengrep`
- Matches:

  ```regex
  (?i)\bopengrep\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bopengrep(?:\s+--[\w-]+)*\s+(?:test|validate|(?:)show|lsp)\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  \bopengrep(?:\s+--[\w-]+)*\s+ci\b|--error\b
  ```
- To make it fail the build, add `--error`.

### Flawfinder

- Rule `flawfinder-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `flawfinder`
- Matches:

  ```regex
  (?i)\bflawfinder\b
  ```
- Not counted from a workflow name when the workflow has a step using:

  ```regex
  (?i)^david-a-wheeler/flawfinder
  ```
- Fails the build only when its `arguments` input matches; otherwise advisory:

  ```regex
  --error-level\b
  ```
- To make it fail the build, add `--error-level=1`.

### mobsfscan

- Rule `mobsfscan-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `mobsf/mobsfscan`, `mobsfscan`
- Matches:

  ```regex
  (?i)^mobsf/mobsfscan$|(?:^|[\s/])mobsfscan(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--no-fail(?:\s|$)
  ```

### CodeQL

- Rule `codeql-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `codeql`, `advancedsecurity-codeql-`
- Matches:

  ```regex
  (?i)\bcodeql\s+(?:database|query|github|resolve|pack)\b|advancedsecurity-codeql-
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)--language[= ]actions(?:\s|$)
  ```

### CodeQL

- Rule `codeql-name-rule`, matched against a workflow's name.
- Grep for: `codeql`
- Matches:

  ```regex
  (?i)\bcodeql\b
  ```
- Not counted from a workflow name when the workflow has a step using:

  ```regex
  (?i)^github/codeql-action/
  ```

### SonarQube

- Rule `sonar-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `sonar`, `sonarsource/`, `analyze`, `withsonarqubeenv`, `waitforqualitygate`
- Matches:

  ```regex
  (?i)(?:^|[\s/\x22\x27(])sonar(qube|cloud|-scanner)\b|sonarsource/|^sonar(?:qube|cloud)analyze$|^withsonarqubeenv$|^waitforqualitygate$
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)(?:^|\s)(?:-x|--exclude-task)\s+sonarqube\b
  ```
- Advisory when its `abortPipeline` input is `false`.

### gosec

- Rule `gosec-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `gosec`, `securego/gosec`
- Matches:

  ```regex
  (?i)\bgosec\b|securego/gosec
  ```

### Bandit

- Rule `bandit-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `bandit`, `pycqa/bandit`
- Matches:

  ```regex
  (?i)\bbandit\b|pycqa/bandit
  ```

### Brakeman

- Rule `brakeman-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `brakeman`
- Matches:

  ```regex
  (?i)\bbrakeman\b
  ```

### Sobelow

- Rule `sobelow-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `sobelow`, `sobelow/action`
- Matches:

  ```regex
  (?i)(?:^|[\s/])sobelow(?:[\s:]|$)|^sobelow/action(?:@|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bmix\s+(?:escript\.install|archive\.install|deps\.\w+|hex\.\w+)\s|\bsobelow\s+--version\b
  ```
- Fails the build only when its `flags` input matches; otherwise advisory:

  ```regex
  --exit\b
  ```
- To make it fail the build, add `--exit`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)--config(?:[= ]|$)
  ```

### Snyk Code

- Rule `snyk-code-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `snyk`
- Matches:

  ```regex
  (?i)\bsnyk\s+code\b
  ```

### Bearer

- Rule `bearer-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `bearer/bearer`, `bearer`
- Matches:

  ```regex
  (?i)bearer/bearer|\bbearer\s+scan\b
  ```

### Checkmarx

- Rule `checkmarx-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `checkmarx`
- Matches:

  ```regex
  (?i)\bcheckmarx\b
  ```

### Veracode

- Rule `veracode-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `veracode`
- Matches:

  ```regex
  (?i)\bveracode\b
  ```

### Horusec

- Rule `horusec-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `horusec`
- Matches:

  ```regex
  (?i)\bhorusec\b
  ```

### GitLab SAST

- Rule `gitlab-sast-template-rule`, matched against an action or image a step uses.
- Grep for: `.gitlab-ci.yml`, `/components/sast/`
- Matches:

  ```regex
  (?i)^(?:jobs|security)/sast(?:\.latest)?\.gitlab-ci\.yml$|/components/sast/
  ```

### scan-build

- Rule `scan-build-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `scan-build`
- Matches:

  ```regex
  (?i)\bscan-build\b
  ```

### CIFuzz

- Rule `cifuzz-rule`, matched against an action or image a step uses.
- Grep for: `google/oss-fuzz/infra/cifuzz/actions/run_fuzzers`
- Matches:

  ```regex
  (?i)^google/oss-fuzz/infra/cifuzz/actions/run_fuzzers$
  ```
- Advisory when its `dry-run` input is `true`.

### ClusterFuzzLite

- Rule `clusterfuzzlite-rule`, matched against an action or image a step uses.
- Grep for: `google/clusterfuzzlite/actions/run_fuzzers`
- Matches:

  ```regex
  (?i)^google/clusterfuzzlite/actions/run_fuzzers$
  ```
- Advisory when its `dry-run` input is `true`.

### cargo-fuzz

- Rule `cargo-fuzz-rule`, matched against a run command.
- Grep for: `cargo`
- Matches:

  ```regex
  (?i)\bcargo\s+(?:\+\S+\s+)?fuzz\s+run\b
  ```

### njsscan

- Rule `njsscan-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `njsscan`
- Matches:

  ```regex
  (?i)\bnjsscan\b
  ```

### Coverity

- Rule `coverity-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `cov-build`, `coverity`, `vapier/coverity-scan-action`
- Matches:

  ```regex
  (?i)(?:(?:^|[\s/])cov-build(?:\.exe)?(?:\s|$)|(?:^|[\s/])coverity\s+capture(?:\s|$)|^vapier/coverity-scan-action$)
  ```
- Never fails a build on its findings: always advisory.

## Suggested when the category has no tooling

- [Semgrep](https://github.com/semgrep/semgrep): A fast multi-language static analysis engine with a large community rule registry.
- [CodeQL](https://github.com/github/codeql-action): GitHub's semantic code analysis engine, free for public repositories and wired into the Security tab.
- [SonarQube](https://github.com/SonarSource/sonarqube-scan-action): Static analysis for security and maintainability across more than twenty languages.
- [gosec](https://github.com/securego/gosec) (Go): A security scanner for Go source code, inspecting the AST for common insecure patterns.
- [Bandit](https://github.com/PyCQA/bandit) (Python): A security linter for Python that flags common insecure constructs.
- [Brakeman](https://github.com/presidentbeef/brakeman) (Ruby): A static analysis security scanner for Ruby on Rails applications.
