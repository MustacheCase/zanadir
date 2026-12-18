# SCA

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

SCA tools help track open-source components and detect vulnerabilities.

## Recognised tools

### GuardDog

- Rule `guarddog-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `guarddog`
- Matches:

  ```regex
  (?i)(?:^|[\s/])guarddog(?:[:@][\w.:-]+)?\s+(?:--log-level[= ]\w+\s+)?\w+\s+(?:scan|verify)(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)--exit-non-zero-on-finding(?:\s|$)
  ```
- To make it fail the build, add `--exit-non-zero-on-finding`.

### blastradius

- Rule `blastradius-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `jondot/blastradius`, `hunt`, `@jondot/blastradius`
- Matches:

  ```regex
  (?im)^jondot/blastradius$|^(?:\S*/)?br\s+hunt(?:\s|$)|(?:^|\s)@jondot/blastradius(?:@\S+)?\s+hunt(?:\s|$)
  ```

### blastradius

- Rule `blastradius-precommit-rule`, matched against a run command.
- Grep for: `blastradius`
- Matches:

  ```regex
  (?m)^blastradius(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  [^\s\S]
  ```
- Unknown, rather than advisory, when the repository has `.br-indicators`: it can set failing there.

### Grype

- Rule `grype-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `grype`
- Matches:

  ```regex
  (?i)(?:^|[\s/])grype(?:[\s:@/]|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  --fail-on\b|(?:^|\s)-f[= ]+\w|\bGRYPE_FAIL_ON_SEVERITY=\S
  ```
- To make it fail the build, add `--fail-on high`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)(?:-c|--config)(?:[= ]|$)|\bGRYPE_CONFIG=
  ```
- Unknown, rather than advisory, when the repository has `.grype.yaml`, `.grype.yml`, `.grype/config.yaml`, `.grype/config.yml`: it can set failing there.

### Trivy

- Rule `trivy-rule`, matched against a run command.
- Grep for: `trivy`
- Matches:

  ```regex
  (?i)\btrivy\s+(?:-[\w-]+(?:[= ]\S+)?\s+)*(?:fs|filesystem|image|i|repo|repository|rootfs|vm|k8s|kubernetes|sbom)(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)--(?:scanners|security-checks)[= ](?:secret|misconfig|config|license|rbac)(?:,(?:secret|misconfig|config|license|rbac))*(?:\s|$)|\s(?:--format|-f)[= ](?:cyclonedx|spdx|spdx-json)\b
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

### Snyk

- Rule `snyk-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `snyk`, `snyksecurityscan`, `snyksecurity`
- Matches:

  ```regex
  (?i)\bsnyk\b|^snyksecurityscan$|^snyksecurity$
  ```
- Advisory when its `DONT_BREAK_BUILD` input is `true`.
- Advisory when its `failOnIssues` input is `false`.

### Anchore

- Rule `anchore-rule`, matched against an action or image a step uses.
- Grep for: `anchore/scan-action`, `anchore`
- Matches:

  ```regex
  (?i)anchore/scan-action|^anchore$
  ```
- Advisory when its `fail-build` input is `false`.

### Dependabot

- Rule `dependabot-rule`, matched against an action or image a step uses.
- Grep for: `dependabot`
- Matches:

  ```regex
  ^dependabot$
  ```

### Renovate

- Rule `renovate-rule`, matched against an action or image a step uses.
- Grep for: `renovate`
- Matches:

  ```regex
  ^renovate$
  ```

### govulncheck

- Rule `govulncheck-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `govulncheck`
- Covers only these ecosystems: Go
- Matches:

  ```regex
  (?i)\bgovulncheck\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--?(?:json(?:=true)?(?:\s|$)|format[= ]+[\x22\x27]?(?:json|sarif|openvex)\b)
  ```
- Advisory when its `output-format` input is `json`.
- Advisory when its `output-format` input is `sarif`.
- Advisory when its `output-format` input is `openvex`.

### bundler-audit

- Rule `bundler-audit-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `bundle`
- Covers only these ecosystems: Ruby
- Matches:

  ```regex
  (?i)\bbundler?[\s:-]audit\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bbundler?[\s:-]audit(?::|\s+)(?:update|version|help)\s*$
  ```

### OSV-Scanner

- Rule `osv-scanner-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `osv-scanner`, `google/osv-scanner-action`
- Matches:

  ```regex
  (?i)\bosv-scanner\b|google/osv-scanner-action
  ```
- Advisory when its `fail-on-vuln` input is `false`.

### pip-audit

- Rule `pip-audit-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `pip-audit`, `pypa/gh-action-pip-audit`
- Covers only these ecosystems: Python
- Matches:

  ```regex
  (?i)\bpip-audit\b|pypa/gh-action-pip-audit
  ```

### Safety

- Rule `safety-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `safety`, `pyupio/safety`
- Covers only these ecosystems: Python
- Matches:

  ```regex
  (?m)(?:^|[\s/])safety\s+(?:--?[\w-]+(?:[= ]+[^\s-]\S*)?\s+)*(?:check|scan)\b|\bpyupio/safety\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --continue-on-error\b
  ```

### cargo-audit

- Rule `cargo-audit-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cargo`, `/audit-check`
- Covers only these ecosystems: Rust
- Matches:

  ```regex
  (?i)\bcargo\s+audit\b|\b(rustsec|actions-rs)/audit-check\b
  ```

### cargo-vet

- Rule `cargo-vet-rule`, matched against a run command.
- Grep for: `cargo`
- Covers only these ecosystems: Rust
- Matches:

  ```regex
  (?i)(?:^|[\s/])cargo(?:\s+\+\S+)?\s+vet(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bcargo(?:\s+\+\S+)?\s+vet(?:\s+--?[\w-]+(?:[= ]+[^\s-]\S*)?)*\s+(?:init|suggest|inspect|diff|certify|import|trust|regenerate|add-exemption|record-violation|fmt|prune|aggregate|explain-audit|dump-graph|gc|renew|help|-h|--help|-V|--version)(?:\s|$)
  ```

### Retire.js

- Rule `retire-js-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `retire`
- Covers only these ecosystems: JavaScript
- Matches:

  ```regex
  (?im)^(?:(?:npx|bunx|pnpx|pnpm\s+dlx|yarn\s+dlx|npm\s+exec)(?:\s+-\S*)*\s+)?(?:\S*/)?retire(?:@\S+)?(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --exitwith[= ]+0+\b
  ```

### nancy

- Rule `nancy-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `nancy`, `nancy-github-action`
- Covers only these ecosystems: Go
- Matches:

  ```regex
  (?i)(?:^|[\s/])nancy(?:[:@]\S+)?(?:\s+-[\w-]+(?:[=\s]\S+)?)*\s+(?:sleuth|lifecycle|iq)\b|\bnancy-github-action\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --no-fail\b
  ```

### npm-audit-rule

- Rule `npm-audit-rule`, matched against a run command.
- Grep for: `audit`
- Covers only these ecosystems: JavaScript
- Matches:

  ```regex
  (?i)\b(npm|yarn|pnpm)\s+audit\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\b(?:npm|yarn|pnpm)\s+audit\s+signatures\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?i)--audit-level[= ]+none\b
  ```

### composer audit

- Rule `composer-audit-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `composer`
- Covers only these ecosystems: PHP
- Matches:

  ```regex
  (?i)\bcomposer(?:\.phar)?\s+(?:-\S+\s+)*audit(?:\s|$)
  ```

### Advanced Security dependency scanning

- Rule `azure-dependency-scanning-rule`, matched against an action or image a step uses.
- Grep for: `advancedsecurity-dependency-scanning`
- Matches:

  ```regex
  (?i)^advancedsecurity-dependency-scanning$
  ```

### GitLab Dependency Scanning

- Rule `gitlab-dependency-scanning-template-rule`, matched against an action or image a step uses.
- Grep for: `.gitlab-ci.yml`, `/components/`
- Matches:

  ```regex
  (?i)^(?:jobs|security)/(?:dependency|container)-scanning(?:\.latest|\.v2)?\.gitlab-ci\.yml$|/components/(?:dependency|container)-scanning/
  ```

### OWASP Dependency-Check

- Rule `dependency-check-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `dependency-check`, `dependencycheck`
- Matches:

  ```regex
  (?i)\bdependency-check(?:\.sh|\.bat)?\b|^dependencycheck(?:publisher)?$
  ```

### audit-ci

- Rule `audit-ci-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `audit-ci`
- Covers only these ecosystems: JavaScript
- Matches:

  ```regex
  (?i)\baudit-ci(?:@\S*)?(?:\s|$)
  ```

### Dependency Review

- Rule `dependency-review-rule`, matched against an action or image a step uses.
- Grep for: `actions/dependency-review-action`
- Matches:

  ```regex
  (?i)^actions/dependency-review-action$
  ```
- Advisory when its `warn-only` input is `true`.

### cargo-deny

- Rule `cargo-deny-advisories-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `cargo`, `embarkstudios/cargo-deny-action`
- Covers only these ecosystems: Rust
- Matches:

  ```regex
  (?i)\bcargo[\s-]deny\b[^\n]*\bcheck\b|embarkstudios/cargo-deny-action
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bcheck\s+(?:(?:licenses|bans|sources)\s*)+$
  ```

### mix_audit

- Rule `mix-audit-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `.audit`, `mix_audit`
- Matches:

  ```regex
  (?i)\bmix\b[^\n]*\b(?:deps|hex)\.audit(?:[\s,+]|$)|(?:^|[\s/])mix_audit(?:\s|$)
  ```

## Suggested when the category has no tooling

- [Grype](https://github.com/anchore/grype): A vulnerability scanner for container images and filesystems.
- [Trivy](https://github.com/aquasecurity/trivy): A simple and comprehensive vulnerability scanner for containers, Kubernetes, and code repositories.
- [Snyk](https://github.com/snyk/cli): A developer-first security tool that finds and automatically fixes vulnerabilities in dependencies.
- [govulncheck](https://github.com/golang/vuln) (Go): Reports the known vulnerabilities that actually reach your code, using the Go module graph and call graph.
- [pip-audit](https://github.com/pypa/pip-audit) (Python): Audits Python environments and requirements files against the Python Packaging Advisory Database.
- [OSV-Scanner](https://github.com/google/osv-scanner): Matches a project's lockfiles against the OSV database, which aggregates advisories across ecosystems.
