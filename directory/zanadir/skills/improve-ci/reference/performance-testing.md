# Performance Testing

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools for load, stress and reliability testing, to verify a system holds up under expected and peak traffic.

## Recognised tools

### k6

- Rule `k6-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `run`, `cloud`, `grafana/run-k6-action`
- Matches:

  ```regex
  (?mi)\bk6\s+(?:run|cloud)\b|grafana/run-k6-action
  ```

### JMeter

- Rule `jmeter-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `jmeter`
- Matches:

  ```regex
  (?i)\bjmeter\b
  ```

### Locust

- Rule `locust-rule`, matched against a run command.
- Grep for: `--headless`
- Matches:

  ```regex
  (?i)(?:^|[\s/])locust\s(?:.*\s)?--headless(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|[\s/])locust\s(?:.*\s)?(?:-l|--list|--show-task-ratio(?:-json)?|-V|--version|-h|--help)(?:\s|$)
  ```

### Gatling

- Rule `gatling-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `gatling`
- Matches:

  ```regex
  (?i)\bgatling\b
  ```

### Apache Bench

- Rule `apache-bench-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Matches:

  ```regex
  (?i)\bapache-?bench\b|\bab\s+-[nckt]\b
  ```

### Artillery

- Rule `artillery-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `artillery`
- Matches:

  ```regex
  (?i)\bartillery\b
  ```

### BlazeMeter

- Rule `blazemeter-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `blazemeter`
- Matches:

  ```regex
  (?i)\bblazemeter\b
  ```

### Taurus

- Rule `taurus-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `bzt`
- Matches:

  ```regex
  (?i)(?:^|[\s/])bzt(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bpip(?:3)?\s+install\b[^\n]*\bbzt\b|\bbzt\s+(?:--help|-h)(?:\s|$)
  ```

### github-action-benchmark

- Rule `github-action-benchmark-rule`, matched against an action or image a step uses.
- Grep for: `/github-action-benchmark`
- Matches:

  ```regex
  (?i)^(?:benchmark-action|rhysd)/github-action-benchmark(?:@|$)
  ```
- Fails the build only when its `fail-on-alert` input matches; otherwise advisory:

  ```regex
  (?i)^true$
  ```
- To make it fail the build, add `true`.

### compressed-size-action

- Rule `compressed-size-action-rule`, matched against an action or image a step uses.
- Grep for: `preactjs/compressed-size-action`
- Matches:

  ```regex
  (?i)^preactjs/compressed-size-action(?:@|$)
  ```
- Never fails a build on its findings: always advisory.

### GitLab Performance Testing

- Rule `gitlab-performance-template-rule`, matched against an action or image a step uses.
- Grep for: `.gitlab-ci.yml`
- Matches:

  ```regex
  (?i)^(?:jobs|verify)/(?:browser|load)-performance(?:-testing)?\.gitlab-ci\.yml$
  ```

### warp

- Rule `warp-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `minio/warp`, `warp`
- Matches:

  ```regex
  (?i)\bminio/warp\b|\bwarp\s+(?:mixed|get|put|delete|list|stat|versioned|multipart|multipart-put|append|retention|fanout|snowball|zip|analyze|cmp|merge|client)\b
  ```

### Size Limit

- Rule `size-limit-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `/size-limit-action`, `size-limit`
- Matches:

  ```regex
  (?im)^(?:andresz1|ant-design)/size-limit-action(?:@|$)|^\s*(?:(?:npx|bunx|pnpx|pnpm\s+(?:dlx|exec)|pnpm|yarn\s+(?:dlx|exec)|yarn|npm\s+exec|bun\s+x)(?:\s+-\S*)*\s+)?(?:\S*/)?size-limit(?:@\S+)?(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--why(?:\s|=|$)
  ```

### bundlewatch

- Rule `bundlewatch-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `jackyef/bundlewatch-gh-action`, `bundlewatch`
- Matches:

  ```regex
  (?im)^jackyef/bundlewatch-gh-action(?:@|$)|^\s*(?:(?:npx|bunx|pnpx|pnpm\s+(?:dlx|exec)|pnpm|yarn\s+(?:dlx|exec)|yarn|npm\s+exec|bun\s+x)(?:\s+-\S*)*\s+)?(?:\S*/)?bundlewatch(?:@\S+)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bbundlewatch(?:@\S+)?\s+update-max-sizes(?:\s|$)
  ```

### Lighthouse CI

- Rule `lighthouse-ci-rule`, matched against a run command.
- Grep for: `utorun`, `ssert`
- Matches:

  ```regex
  (?im)^\s*(?:(?:npx|bunx|pnpx|pnpm\s+(?:dlx|exec)|pnpm|yarn\s+(?:dlx|exec)|yarn|npm\s+exec|bun\s+x)(?:\s+(?:(?:-p|--package)\s+\S+|-\S*))*\s+)?(?:@lhci/cli(?:@\S+)?|(?:\S*/)?lhci)(?:\s+-\S*)*\s+(?:autorun|assert)(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:assert(?:\s|$)|--assert\.)
  ```
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)--config(?:[= ]|$)|(?:^|\s)autorun(?:\s+--collect\.[^\s=]+(?:=(?:\x27[^\x27]*\x27|\x22[^\x22]*\x22|\S*)|\s+(?:\x27[^\x27]*\x27|\x22[^\x22]*\x22|[^-\s]\S*))?)*\s*$
  ```
- Unknown, rather than advisory, when the repository has `.lighthouserc.cjs`, `lighthouserc.cjs`, `.lighthouserc.mjs`, `lighthouserc.mjs`, `.lighthouserc.js`, `lighthouserc.js`, `.lighthouserc.json`, `lighthouserc.json`, `.lighthouserc.yml`, `lighthouserc.yml`, `.lighthouserc.yaml`, `lighthouserc.yaml`: it can set failing there.

### Lighthouse CI

- Rule `lighthouse-ci-action-rule`, matched against an action or image a step uses.
- Grep for: `treosh/lighthouse-ci-action`
- Matches:

  ```regex
  (?i)^treosh/lighthouse-ci-action(?:@|$)
  ```
- Fails the build only when its `budgetPath` input matches; otherwise advisory:

  ```regex
  \S
  ```
- To make it fail the build, add `./budget.json`.
- Unknown, rather than advisory, when the repository has `.lighthouserc.cjs`, `lighthouserc.cjs`, `.lighthouserc.mjs`, `lighthouserc.mjs`, `.lighthouserc.js`, `lighthouserc.js`, `.lighthouserc.json`, `lighthouserc.json`, `.lighthouserc.yml`, `lighthouserc.yml`, `.lighthouserc.yaml`, `lighthouserc.yaml`: it can set failing there.

### CodSpeed

- Rule `codspeed-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `codspeedhq/action`, `codspeed`
- Matches:

  ```regex
  (?im)^codspeedhq/action(?:@|$)|^\s*(?:\S*/)?codspeed(?:\s+-\S+(?:\s+[^-\s]\S*)?)*\s+(?:run|exec)(?:\s|$)
  ```

## Suggested when the category has no tooling

- [k6](https://github.com/grafana/k6): Grafana k6 is an open-source, developer-friendly, and extensible load testing tool. k6 allows you to prevent performance issues and proactively improve reliability.
- [JMeter](https://github.com/apache/jmeter): An Apache project designed to load test functional behavior and measure performance, with support for various protocols and servers.
- [Gatling](https://github.com/gatling/gatling): A highly capable load testing tool built for continuous integration and testing web applications, with a focus on maintainability and developer productivity.
- [Apache Bench](https://httpd.apache.org/docs/2.4/programs/ab.html): A simple command line tool for benchmarking HTTP servers, part of the Apache HTTP server project, ideal for quick performance checks.
- [Artillery](https://github.com/artilleryio/artillery): An easy-to-use load testing and functional testing toolkit for testing microservices and APIs with support for multiple protocols.
- [Taurus](https://github.com/Blazemeter/taurus): Taurus is an open-source framework that runs JMeter, Gatling, Locust, and other load tests from YAML configuration. Configured pass/fail criteria can stop a run as failed; sample failures alone do not necessarily produce a non-zero exit code.
