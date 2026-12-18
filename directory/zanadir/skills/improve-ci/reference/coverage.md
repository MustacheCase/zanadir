# Coverage

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools for measuring code coverage to ensure testing completeness and software quality.

## Recognised tools

### JaCoCo

- Rule `jacoco-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `jacoco`
- Matches:

  ```regex
  (?i)\bjacoco\b
  ```

### Kover

- Rule `kover-rule`, matched against a run command.
- Grep for: `kover`
- Matches:

  ```regex
  (?:^|[\s:\x22\x27])kover(?:(?:Html|Xml|Binary)Report|Verify|Log)\w*(?:[\s\x22\x27]|$)
  ```

### Cobertura

- Rule `cobertura-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cobertura`
- Matches:

  ```regex
  (?i)\bcobertura
  ```

### ReportGenerator

- Rule `reportgenerator-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `danielpalme/reportgenerator-github-action`, `reportgenerator`
- Matches:

  ```regex
  (?i)^danielpalme/reportgenerator-github-action$|(?:^|[\s/])reportgenerator(?:\.exe)?(?:\s|$)
  ```

### CodeCoverageSummary

- Rule `codecoveragesummary-rule`, matched against an action or image a step uses.
- Grep for: `irongut/codecoveragesummary`
- Matches:

  ```regex
  (?i)^irongut/codecoveragesummary$
  ```

### Codecov

- Rule `codecov-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `codecov`
- Matches:

  ```regex
  (?i)\bcodecov\b
  ```

### Coveralls

- Rule `coverallsapp-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `coveralls`
- Matches:

  ```regex
  (?i)\bcoveralls(app)?\b
  ```

### python-coverage-comment-action

- Rule `python-coverage-comment-rule`, matched against an action or image a step uses.
- Grep for: `/python-coverage-comment-action`
- Matches:

  ```regex
  (?i)^(?:py-cov-action|ewjoachim)/python-coverage-comment-action$
  ```

### pytest-coverage-comment

- Rule `pytest-coverage-comment-rule`, matched against an action or image a step uses.
- Grep for: `mishakav/pytest-coverage-comment`
- Matches:

  ```regex
  (?i)^mishakav/pytest-coverage-comment$
  ```

### vitest-coverage-report-action

- Rule `vitest-coverage-report-rule`, matched against an action or image a step uses.
- Grep for: `davelosert/vitest-coverage-report-action`
- Matches:

  ```regex
  (?i)^davelosert/vitest-coverage-report-action$
  ```

### lcov-reporter-action

- Rule `lcov-reporter-rule`, matched against an action or image a step uses.
- Grep for: `romeovs/lcov-reporter-action`
- Matches:

  ```regex
  (?i)^romeovs/lcov-reporter-action$
  ```

### github-actions-report-lcov

- Rule `report-lcov-rule`, matched against an action or image a step uses.
- Grep for: `zgosalvez/github-actions-report-lcov`
- Matches:

  ```regex
  (?i)^zgosalvez/github-actions-report-lcov$
  ```

### coverage-results-step-rule

- Rule `coverage-results-step-rule`, matched against an action or image a step uses.
- Grep for: `publishcodecoverageresults`, `recordcoverage`, `publishcoverage`, `coverage_report`, `julia-actions/julia-processcoverage`
- Matches:

  ```regex
  (?i)^(?:publishcodecoverageresults|recordcoverage|publishcoverage|coverage_report|julia-actions/julia-processcoverage)$
  ```

### coverage-command-rule

- Rule `coverage-command-rule`, matched against an action or image a step uses, or a run command.
- Matches:

  ```regex
  (?i)\b(pytest)\b[^\n]*\s--cov\b|\b(coverage)\s+(?:run|report|xml|combine)\b|\bdiff-cover\b|\b(go\s+test)\b[^\n]*\s-cover(?:profile|pkg|mode)?\b|\b(jest|vitest)\b[^\n]*\s--coverage\b|\bnyc\b|\bcargo\s+(?:tarpaulin|llvm-cov)\b|\b(phpunit)\b[^\n]*\s--coverage-|\bcoverlet\b|XPlat Code Coverage|\bgo-test-coverage\b|(?:^|[\s/])(gcovr)(?:\s|$)|\bthreeal/(gcovr)-action\b|(?:^|\n)\(?\s*(?:time\s+)?(?:(?:npx|bunx|pnpx|pnpm(?:\s+(?:exec|dlx))?|yarn(?:\s+(?:exec|dlx))?|npm\s+exec|bun\s+x)(?:\s+-\S*)*\s+|\S*/)?(c8)(?:@\S+)?(?:\s|$)|(?:^|\n)node\s+(?:--\s+)?(?:\S*/)?(c8)\.js(?:\s|$)
  ```

## Suggested when the category has no tooling

- [pytest-cov](https://github.com/pytest-dev/pytest-cov) (Python): Measures coverage of a pytest run; --cov-fail-under fails the build below a set floor.
- [go-test-coverage](https://github.com/vladopajic/go-test-coverage) (Go): Checks the coverage profile of go test against a total, package or file threshold and fails below it.
- [Codecov](https://github.com/codecov/codecov-action): A GitHub Action for integrating Codecov, a tool for measuring and analyzing code coverage.
- [Coveralls](https://github.com/coverallsapp/github-action): A GitHub Action for Coveralls, which tracks code coverage history and reports on coverage changes.
- [JaCoCo](https://github.com/jacoco/jacoco) (Java): A code coverage library for Java that can be integrated into GitHub Actions.
