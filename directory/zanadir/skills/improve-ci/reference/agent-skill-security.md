# Agent Skill Security

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools that scan agent skills (SKILL.md files and their scripts) for prompt injection, data exfiltration, malicious code and over-broad permissions before an agent runs them.

## Recognised tools

### SkillSpector

- Rule `skillspector-rule`, matched against a run command.
- Grep for: `skillspector`
- Matches:

  ```regex
  (?i)\bskillspector(?::[\w.-]+)?\s+scan\b
  ```

### Cisco Skill Scanner

- Rule `cisco-skill-scanner-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `cisco-ai-defense/skill-scanner`, `skill-scanner`
- Matches:

  ```regex
  (?i)\bcisco-ai-defense/skill-scanner\b|(?:^|[\s/])skill-scanner\s+scan(?:-all|-repo)?\b
  ```

### Snyk Agent Scan

- Rule `snyk-agent-scan-rule`, matched against a run command.
- Grep for: `snyk-agent-scan`
- Matches:

  ```regex
  (?i)\bsnyk-agent-scan\b
  ```
- Not counted when the matched text also matches:

  ```regex
  --no-skills\b
  ```

### Stroq

- Rule `stroq-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `aggib/stroq-action`, `inspect`
- Matches:

  ```regex
  (?i)^aggib/stroq-action$|(?:^|[\s/])(?:stroq|@stroq/cli(?:@\S+)?)\s+inspect(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s)--env(?:[\s=]|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?i)--fail-on[= ]+[\x22\x27]?none\b
  ```
- Advisory when its `fail-on` input is `none`.

### Stroq

- Rule `stroq-vet-rule`, matched against a run command.
- Grep for: `stroq`, `@stroq/cli`
- Matches:

  ```regex
  (?i)(?:^|[\s/])(?:stroq|@stroq/cli(?:@\S+)?)\s+vet(?:\s|$)
  ```
- Never fails a build on its findings: always advisory.

### HOL AI Plugin Scanner

- Rule `hol-plugin-scanner-score-rule`, matched against an action or image a step uses.
- Grep for: `hashgraph-online/ai-plugin-scanner-action`
- Matches:

  ```regex
  (?i)^hashgraph-online/ai-plugin-scanner-action$
  ```
- Fails the build only when its `min_score` input matches; otherwise advisory:

  ```regex
  ^0*[1-9][0-9]*$
  ```
- To make it fail the build, add `80`.

### HOL AI Plugin Scanner

- Rule `hol-plugin-scanner-severity-rule`, matched against an action or image a step uses.
- Grep for: `hashgraph-online/ai-plugin-scanner-action`
- Matches:

  ```regex
  (?i)^hashgraph-online/ai-plugin-scanner-action$
  ```
- Fails the build only when its `fail_on_severity` input matches; otherwise advisory:

  ```regex
  (?i)^(?:critical|high|medium|low|info)$
  ```
- To make it fail the build, add `high`.

### Ironheights

- Rule `ironheights-rule`, matched against a run command.
- Grep for: `ironheights`, `scan`
- Matches:

  ```regex
  (?im)(?:^|[\s/])ironheights(?:@\S+)?\s+scan(?:\s|$)|^(?:\S*/)?ih\s+scan(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s)--(?:stdin|text)(?:[\s=]|$)
  ```

### Ironheights

- Rule `ironheights-action-rule`, matched against an action or image a step uses.
- Grep for: `frank-masciopinto/ironheights`
- Matches:

  ```regex
  (?i)^frank-masciopinto/ironheights$
  ```
- Fails the build only when its `mode` input matches; otherwise advisory:

  ```regex
  (?i)^\s*(?:scan|both)?\s*$
  ```
- To make it fail the build, add `scan`.

## Suggested when the category has no tooling

- [Cisco Skill Scanner](https://github.com/cisco-ai-defense/skill-scanner): Scans agent skills with static rules, dataflow analysis and an optional LLM judge, with SARIF output and a severity threshold to fail the build.
- [SkillSpector](https://github.com/NVIDIA/SkillSpector): NVIDIA's scanner for vulnerabilities, malicious patterns and supply-chain risk in agent skills; gives each a 0-100 risk score and fails the build above 50.
- [Snyk Agent Scan](https://github.com/snyk/agent-scan): Scans agent skills and MCP servers for prompt injection, tool poisoning and toxic flows; --ci fails the build on findings.
- [Ironheights](https://github.com/Frank-Masciopinto/ironheights): Rule-based scanner that grades each agent skill A-F for prompt injection, credential exfiltration, remote instructions and obfuscated payloads; fails the build on review or block findings.
