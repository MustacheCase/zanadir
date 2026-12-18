# Secrets Detection

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools that help detect sensitive information such as secrets, API keys, and credentials in source code and configurations.

## Recognised tools

### Kingfisher

- Rule `kingfisher-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `kingfisher`, `ghcr.io/mongodb/kingfisher`
- Matches:

  ```regex
  (?i)(?:^|[\s/])kingfisher\s+scan(?:\s|$)|ghcr\.io/mongodb/kingfisher(?::[\w.\-]+)?(?:\s|$)
  ```

### Gitleaks

- Rule `gitleaks-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `gitleaks`
- Matches:

  ```regex
  (?i)\bgitleaks\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --exit-code[= ]+0\b
  ```

### Talisman

- Rule `talisman-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `talisman`
- Matches:

  ```regex
  (?i)(?:^|[\s/])talisman(?:-secrets-scan-action)?(?:[\s:/@]|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)(?:^|\s)(?:--checksum|-c)(?:[= ]|$)
  ```
- Partial when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)(?:--githook|-g)[= ]?pre-commit\b
  ```

### ripsecrets

- Rule `ripsecrets-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `ripsecrets`
- Matches:

  ```regex
  (?i)(?:^|[\s/])ripsecrets(?:[\s:;|&@]|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)^(?:\S*/)?ripsecrets\s+--install-pre-commit\s*$
  ```

### secretlint

- Rule `secretlint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `secretlint`
- Matches:

  ```regex
  (?i)(?:^|[\s/@])secretlint(?:[\s/:;|&@]|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bsecretlint\s+--init\s*$
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--output(?:[=\s]|$)
  ```

### TruffleHog

- Rule `trufflehog-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `trufflehog`
- Matches:

  ```regex
  (?i)\btrufflehog\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  --fail(?:=true)?(?:\s|$)
  ```
- To make it fail the build, add `--fail`.

### GitGuardian

- Rule `gitguardian-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `gshield`, `itguardian`
- Matches:

  ```regex
  (?i)\b(?:ggshield|gitguardian)\b
  ```

### detect-secrets

- Rule `detect-secrets-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `secrets`
- Matches:

  ```regex
  (?i)\bdetect[-_]?secrets\b
  ```

### git-secrets

- Rule `git-secrets-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `secrets`
- Matches:

  ```regex
  (?i)\bgit[- ]secrets\b
  ```

### GitLab Secret Detection

- Rule `gitlab-secret-detection-template-rule`, matched against an action or image a step uses.
- Grep for: `/secret-detection`, `/components/secret-detection/`
- Matches:

  ```regex
  (?i)^(?:jobs|security)/secret-detection(?:\.latest)?\.gitlab-ci\.yml$|/components/secret-detection/
  ```

### Trivy

- Rule `trivy-secret-rule`, matched against a run command.
- Grep for: `canners`, `ecurity-checks`
- Matches:

  ```regex
  (?i)\btrivy\b[^\n]*--(?:scanners|security-checks)[= ](?:[\w-]+,)*secret\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --exit-code[= ]+0+\b|\bTRIVY_EXIT_CODE=0+\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  --exit-code[= ]+0*[1-9]|\bTRIVY_EXIT_CODE=0*[1-9]
  ```
- To make it fail the build, add `--exit-code 1`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)(?:-c|--config)(?:[= ]|$)|\bTRIVY_CONFIG=
  ```
- Unknown, rather than advisory, when the repository has `trivy.yaml`: it can set failing there.

### Semgrep

- Rule `semgrep-secrets-rule`, matched against a run command.
- Grep for: `semgrep`
- Matches:

  ```regex
  (?i)\bsemgrep\b[^\n]*\bp/(?:secrets|gitleaks)\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  \bsemgrep\s+ci\b|--error\b
  ```
- To make it fail the build, add `--error`.

## Suggested when the category has no tooling

- [Gitleaks](https://github.com/gitleaks/gitleaks): A fast and configurable tool for detecting secrets in Git repositories.
- [TruffleHog](https://github.com/trufflesecurity/trufflehog): Searches through Git repositories for secrets and credentials using entropy analysis and pattern matching.
- [GitGuardian CLI](https://github.com/GitGuardian/ggshield): A CLI tool to prevent sensitive data leaks by scanning repositories, commits, and code.
- [Detect-Secrets](https://github.com/Yelp/detect-secrets): An enterprise-friendly tool to detect secrets in source code using pre-commit hooks.
