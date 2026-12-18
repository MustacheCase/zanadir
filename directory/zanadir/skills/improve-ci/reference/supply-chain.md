# Supply Chain

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools that record what a build contains and prove where it came from, so a compromised dependency or artifact can be traced rather than guessed at.

## Recognised tools

### Syft

- Rule `syft-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `syft`, `anchore/sbom-action`
- Matches:

  ```regex
  (?i)\bsyft\b|anchore/sbom-action
  ```

### CycloneDX

- Rule `cyclonedx-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cyclonedx`, `cdxgen`
- Matches:

  ```regex
  (?i)\bcyclonedx\b|\bcdxgen\b
  ```

### SPDX tools

- Rule `spdx-tools-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `spdx-sbom-generator`, `spdx-tools`
- Matches:

  ```regex
  (?i)spdx-sbom-generator|\bspdx-tools\b
  ```

### Cosign

- Rule `cosign-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cosign`
- Matches:

  ```regex
  (?i)\bcosign\b
  ```

### npm audit signatures

- Rule `npm-audit-signatures-rule`, matched against a run command.
- Grep for: `signatures`
- Matches:

  ```regex
  (?i)\b(?:npm|yarn|pnpm)\s+audit\s+signatures\b
  ```

### lockfile-lint

- Rule `lockfile-lint-rule`, matched against a run command.
- Grep for: `lockfile-lint`
- Matches:

  ```regex
  (?im)^(?:(?:npx|bunx|pnpx|(?:pnpm|yarn)(?:\s+(?:dlx|exec))?|npm\s+exec|bun\s+x)(?:\s+-\S*)*\s+)?(?:[^\s=]*/)?lockfile-lint(?:@\S+)?(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|[\s/])lockfile-lint(?:@\S+)?\s+(?:[^\n]*\s)?(?:--(?:validate-https|allowed-hosts|allowed-schemes|allowed-urls|validate-integrity(?:-strict)?|validate-package-names)|-[saouin])(?:[=\s]|$)
  ```
- Unknown, rather than advisory, when the command matches:

  ```regex
  ^(?:(?:sudo|[A-Za-z_][A-Za-z0-9_]*=\S*)\s+)*(?:(?:npx|bunx|pnpx|(?:pnpm|yarn)(?:\s+(?:dlx|exec))?|npm\s+exec|bun\s+x)(?:\s+-\S*)*\s+)?(?:[^\s=]*/)?lockfile-lint(?:@\S+)?\s*$
  ```
- Unknown, rather than advisory, when the repository has `.lockfile-lintrc`, `.lockfile-lintrc.json`, `.lockfile-lintrc.yaml`, `.lockfile-lintrc.yml`, `.lockfile-lintrc.js`, `.lockfile-lintrc.cjs`, `.lockfile-lintrc.mjs`, `lockfile-lint.config.js`, `lockfile-lint.config.cjs`, `lockfile-lint.config.mjs`: it can set failing there.

### SLSA

- Rule `slsa-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `slsa-framework/`, `slsa`
- Matches:

  ```regex
  (?i)slsa-framework/|\bslsa\b
  ```

### in-toto

- Rule `in-toto-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `in-toto`
- Matches:

  ```regex
  (?i)\bin-toto\b
  ```

### GitHub Artifact Attestations

- Rule `github-attestation-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `actions/attest`
- Matches:

  ```regex
  (?i)\bactions/attest(?:-build-provenance|-sbom)?(?:$|[@\s])
  ```

### npm provenance

- Rule `npm-provenance-rule`, matched against a run command, or a job's environment.
- Grep for: `npm_config_provenance=`, `--provenance`
- Matches:

  ```regex
  (?im)(?:^|\s)npm_config_provenance=[\x22\x27]?(?:true|1)[\x22\x27]?$|\b(?:npm|pnpm|yarn)\s+(?:[^\n]*\s)?publish\b[^\n]*\s--provenance(?:=true)?(?:\s|$)
  ```

### PyPI attestations

- Rule `pypi-attestations-rule`, matched against a run command.
- Grep for: `--attestations`, `attestations`
- Matches:

  ```regex
  (?i)\btwine\s+upload\b[^\n]*\s--attestations(?:\s|$)|\bpypi[-_]attestations\s+sign\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)test\.pypi\.org|\s(?:-r|--repository)[= ]testpypi\b
  ```

### Sigstore

- Rule `sigstore-python-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `sigstore/gh-action-sigstore-python`, `sigstore`
- Matches:

  ```regex
  (?i)^sigstore/gh-action-sigstore-python$|(?:^|\s)sigstore\s+(?:-\S+\s+)*(?:sign|attest)(?:\s|$)
  ```

### Trivy

- Rule `trivy-sbom-rule`, matched against a run command.
- Grep for: `trivy`
- Matches:

  ```regex
  (?i)\btrivy\b[^\n]*\s(?:--format|-f)[= ](?:cyclonedx|spdx|spdx-json)\b
  ```

### os-code-signing-rule

- Rule `os-code-signing-rule`, matched against a run command.
- Grep for: `codesign`, `notarytool`, `signtool`, `osslsigncode`, `rcodesign`
- Matches:

  ```regex
  (?i)(?:^|\n)(?:xcrun\s+)?(codesign)\s(?:[^\n]*\s)?(?:-s|--sign)[= ]+[^\s-]|(?:^|\n)(?:xcrun\s+)?(notarytool)\s+submit\b|(?:^|\n)(signtool)(?:\.exe)?\s+sign\b|(?:^|\n)(osslsigncode|rcodesign)\s+sign\b
  ```

### Azure Artifact Signing

- Rule `azure-artifact-signing-rule`, matched against an action or image a step uses.
- Grep for: `-signing-action`
- Matches:

  ```regex
  (?i)^azure/(?:trusted|artifact)-signing-action$
  ```

### Gradle Wrapper Validation

- Rule `gradle-wrapper-validation-rule`, matched against an action or image a step uses.
- Grep for: `actions/wrapper-validation`, `wrapper-validation-action`
- Matches:

  ```regex
  (?i)^gradle/(?:actions/wrapper-validation|wrapper-validation-action)$
  ```

### SignPath

- Rule `signpath-rule`, matched against an action or image a step uses.
- Grep for: `signpath/github-action-submit-signing-request`
- Matches:

  ```regex
  (?i)^signpath/github-action-submit-signing-request$
  ```

### SSL.com eSigner

- Rule `esigner-rule`, matched against an action or image a step uses.
- Grep for: `sslcom/esigner-codesign`
- Matches:

  ```regex
  (?i)^sslcom/esigner-codesign$
  ```

## Suggested when the category has no tooling

- [Syft](https://github.com/anchore/syft): Generates an SBOM from container images and filesystems, in SPDX or CycloneDX format.
- [CycloneDX](https://github.com/cdxgen/cdxgen): Generates CycloneDX bills of materials across many language ecosystems.
- [Cosign](https://github.com/sigstore/cosign): Signs and verifies container images and artifacts, keylessly via Sigstore.
- [SLSA GitHub Generator](https://github.com/slsa-framework/slsa-github-generator): Produces SLSA provenance for a build, attesting how an artifact was produced.
- [GitHub Artifact Attestations](https://github.com/actions/attest-build-provenance): Creates signed build provenance for artifacts directly from a workflow.
