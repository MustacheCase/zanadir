# End Of Life

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools for identifying outdated or end-of-life software packages to ensure system security and compliance.

## Recognised tools

### xeol

- Rule `xeol-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `xeol-io/xeol-action`, `xeol`
- Matches:

  ```regex
  (?i)(?:xeol-io/xeol-action|\bxeol\b)
  ```

### Trivy

- Rule `trivy-eol-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `exit-on-eol`
- Matches:

  ```regex
  (?i)exit-on-eol
  ```

### Docker Scout

- Rule `docker-scout-eol-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `scout`
- Matches:

  ```regex
  (?i)\bscout\b[^\n]*\beol\b
  ```

## Suggested when the category has no tooling

- [Trivy](https://github.com/aquasecurity/trivy): Scans images and filesystems, and fails a build with --exit-on-eol once the operating system has reached end of life.
- [Docker Scout](https://github.com/docker/scout-action): Evaluates images against policies that include out-of-date and end-of-life base images, and recommends a supported replacement.
