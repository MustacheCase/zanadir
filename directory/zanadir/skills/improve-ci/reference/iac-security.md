# IaC Security

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools that scan Terraform, CloudFormation, Kubernetes and container definitions for misconfigurations before they reach a cloud account.

## Recognised tools

### Checkov

- Rule `checkov-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `checkov`, `bridgecrewio/checkov`
- Matches:

  ```regex
  (?i)\bcheckov\b|bridgecrewio/checkov
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --soft-fail(?:\s|$)
  ```
- Advisory when its `soft_fail` input is `true`.

### tfsec

- Rule `tfsec-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `tfsec`
- Matches:

  ```regex
  (?i)\btfsec\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --soft-fail(?:\s|$)
  ```
- Advisory when its `soft_fail` input is `true`.

### Terrascan

- Rule `terrascan-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `terrascan`
- Matches:

  ```regex
  (?i)\bterrascan\b
  ```

### KICS

- Rule `kics-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `kics`, `checkmarx/kics`
- Matches:

  ```regex
  (?i)\bkics\b|checkmarx/kics
  ```

### Polaris

- Rule `polaris-rule`, matched against a run command.
- Grep for: `polaris`
- Matches:

  ```regex
  (?im)(?:^(?:\S*/)?|/)polaris(?::[\w.-]+|@sha256:[0-9a-f]+)?\s+(?:-[\w-]+(?:[= ]\S+)?\s+)*audit(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  --set-exit-code-on-danger(?:=true)?(?:\s|$)|--set-exit-code-below-score[= ]+(?:[1-9]|[1-9][0-9]|100)(?:\s|$)
  ```
- To make it fail the build, add `--set-exit-code-on-danger`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  --set-exit-code-below-score[= ]+(?:\$\{|\$\(|\$[A-Za-z_])|--set-exit-code-on-danger=\$
  ```

### Kubescape

- Rule `kubescape-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `kubescape`
- Matches:

  ```regex
  (?i)\bkubescape\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  --severity-threshold\b|--compliance-threshold[= ]+(?:0*[1-9]|0*\.\d*[1-9])
  ```
- To make it fail the build, add `--severity-threshold high`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  --fail-threshold\b|(?:^|\s)-t[= ]+\S
  ```

### Dockle

- Rule `dockle-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `dockle`, `goodwithtech/dockle`
- Matches:

  ```regex
  (?im)^(?:\S*/)?dockle(?:\s|$)|(?:^|[\s/])goodwithtech/dockle(?:-action)?(?::[\w.-]+|@[\w.:-]+)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)^(?:docker|podman)\s+(?:image\s+)?pull\s
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)(?:--exit-code|-c)[= ]+0+(?:\s|$)
  ```
- Advisory when its `exit-code` input is `0`.
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--exit-code|-c)[= ]+0*[1-9][0-9]*(?:\s|$)
  ```
- To make it fail the build, add `--exit-code 1`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)(?:--exit-code|-c)(?:[= ]|$)
  ```

### KubeLinter

- Rule `kube-linter-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `kube-linter`, `stackrox/kube-linter-action`
- Matches:

  ```regex
  (?i)(?:^|[^\w-])kube-linter(?::[\w.-]+|@sha256:[0-9a-f]+)?\s+(?:-[\w-]+(?:[= ]\S+)?\s+)*lint(?:\s|$)|(?:^|[\s/])stackrox/kube-linter-action(?:@|\s|$)
  ```

### kube-score

- Rule `kube-score-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `kube-score`
- Matches:

  ```regex
  (?i)\bkube-score\s+(?:-[\w-]+(?:[= ]\S+)?\s+)*score(?:\s|$)
  ```

### kubeconform

- Rule `kubeconform-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `kubeconform`, `yannh/kubeconform`
- Matches:

  ```regex
  (?im)^(?:\S*/)?(?:helm\s+)?kubeconform(?:\s|$)|\byannh/kubeconform(?:[:@\s]|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)^\S*kubeconform\s+-v$
  ```

### kubeval

- Rule `kubeval-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `kubeval`, `garethr/kubeval`, `instrumenta/kubeval-action`
- Matches:

  ```regex
  (?im)^(?:\S*/)?(?:helm\s+)?kubeval(?:\s|$)|\bgarethr/kubeval(?:[:@\s]|$)|\binstrumenta/kubeval-action\b
  ```

### Conftest

- Rule `conftest-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `conftest`
- Matches:

  ```regex
  (?i)\bconftest\s+(?:-[\w-]+(?:[= ]\S+)?\s+)*test(?:\s|$)
  ```

### Snyk IaC

- Rule `snyk-iac-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `snyk`
- Matches:

  ```regex
  (?i)\bsnyk\s+iac\b
  ```

### Trivy

- Rule `trivy-config-rule`, matched against a run command.
- Grep for: `trivy`, `canners`, `ecurity-checks`
- Matches:

  ```regex
  (?i)\btrivy\s+(?:-[\w-]+(?:[= ]\S+)?\s+)*(?:config|conf)(?:\s|$)|\btrivy\b[^\n]*--(?:scanners|security-checks)[= ](?:[\w-]+,)*(?:misconfig|config)\b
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

### cfn-nag

- Rule `cfn-nag-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cfn`
- Matches:

  ```regex
  (?i)\bcfn[-_]nag\b
  ```

### cfn-lint

- Rule `cfn-lint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cfn-lint`
- Matches:

  ```regex
  (?i)\bcfn-lint\b
  ```

### CloudFormation Guard

- Rule `cfn-guard-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cfn-guard`
- Matches:

  ```regex
  (?i)(?:^|[\s/;&|(])cfn-guard\s+validate(?:\s|$)
  ```

### GitLab IaC Scanning

- Rule `gitlab-sast-iac-template-rule`, matched against an action or image a step uses.
- Grep for: `.gitlab-ci.yml`
- Matches:

  ```regex
  (?i)^(?:jobs|security)/sast-iac(?:\.latest)?\.gitlab-ci\.yml$
  ```

## Suggested when the category has no tooling

- [Checkov](https://github.com/bridgecrewio/checkov): A policy-as-code scanner covering Terraform, CloudFormation, Kubernetes, Helm and ARM templates.
- [Trivy](https://github.com/aquasecurity/trivy): Its config scanner flags insecure Terraform, CloudFormation, Kubernetes, Helm and Dockerfiles. It took over tfsec's checks.
- [KICS](https://github.com/Checkmarx/kics): Finds security vulnerabilities and misconfigurations in infrastructure code.
- [Kubescape](https://github.com/kubescape/kubescape): Scans Kubernetes manifests and clusters against security frameworks such as NSA and MITRE.
