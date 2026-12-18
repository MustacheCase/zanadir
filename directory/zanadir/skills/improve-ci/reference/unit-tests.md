# Unit Tests

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools and frameworks for unit testing in CI pipelines.

## Recognised tools

### a workflow or job named test

- Rule `unit-test-rule`, matched against a workflow's name, or a job's name.
- Grep for: `test`
- Matches:

  ```regex
  (?i)\btests?\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\b(?:deploy|deployment|publish|report|results?|matrix|discover|deps|snyk|oidc|attest|notify|upload)\b
  ```

### unit-test-command-rule

- Rule `unit-test-command-rule`, matched against a run command.
- Grep for: `test`, `test`, `composer`, `artisan`, `pytest`, `rspec`, `hpunit`, `est`, `jest`, `mocha`, `vitest`, `ctest`, `tox`, `test`, `verify`, `gradle`, `package`, `install`, `deploy`, `gradle`, `test`, `mill`, `scala-cli`, `unittest`, `test`, `nox`, `unit`, `test`, `bundle`, `meson`, `test`, `xcodebuild`, `test`, `test`, `nextest`, `cargo`, `bats`, `gotestsum`, `gotest.tools/`, `playwright`, `cabal`, `stack`, `--test`, `dune`, `busted`, `luarocks`, `unittest`, `helmunittest/helm-unittest`, `bazel`
- Matches:

  ```regex
  (?i)\b(?:go|cargo|dotnet)\s+test\b|\b(?:npm|yarn|pnpm)\s+(?:run\s+)?test\b|\bcomposer\s+(?:(?:run|run-script)\s+)?test\b|\bphp\s+artisan\s+test\b|\b(?:pytest|rspec|phpunit|pest|jest|mocha|vitest|ctest|tox)\b|\b(mvnw?)\s[^\n]*\b(?:test|verify)\b|\b(gradlew?)\s[^\n]*\b(?:test|check)\b|\b(mvnw?)\s(?:[^\n]*\s)?(?:package|install|deploy)(?:\s|$)|\b(gradlew?)\s(?:[^\n]*\s)?(?:\S*:)?build(?:\s|$)|\b(sbtn?)(?:\.bat)?\s(?:[^\n]*?[\s\x22\x27;+/:])?(?-i:test(?:Full|Only|Quick)?)(?:[\s\x22\x27;]|$)|\b(mill)w?(?:\.bat)?\s(?:[^\n]*?[\s.\x22\x27\]])?(?-i:test(?:Forked|Local|Cached|Only)?)(?:[\s\x22\x27+\[]|$)|\b(scala-cli(?:\s+--power)?\s+(?-i:test))(?:\s|$)|\bpython[\d.]*(?:\s+(?:-[WX]\s+\S+|-\S+))*\s+-m\s+(unittest)\b|\b(?:bun|deno|swift|mix|flutter|dart|hatch|gleam)\s+test\b|(?:^|[\s/])(nox)(?:\s+(?:-p|--python)(?:=|\s+)\S+)*(?:\s+--(?:\s|$)|\s*$)|(?:^|[\s/])(nox)(?:\s+(?:[^\s-]\S*|-[^\s-]\S*|--\S+))*\s+(?:-[a-z]*[se]|--sessions?)(?:=|\s+)(?:[^\s-]\S*\s+)*(?:[^\s-]\S*[-_])?(?:unit(?:tests?)?|tests?)(?:[-_(]\S*)?(?:\s|$)|\bbundle\s+exec\s+rspec\b|\bmeson\s+test\b|(?:^|[\s/])(rake|rails)\s+(?:[^\s-]\S*\s+)*(?-i:test(?::[\w:-]+)?)(?:\s|$)|(?:^|[\s/])(xcodebuild)\s(?:[^\n]*\s)?(?-i:test(?:-without-building)?)(?:\s|$)|\b(zig)\s+(?:build\b[^\n]*\s)?test(?:\s|$)|\brun[-_]tests?\.sh\b|\bcargo\s+nextest\s+(?:run|r)\b|\bcargo\s+(?:-\S+\s+)*miri\s+(?:test|nextest\s+(?:run|r))\b|(?:^|\n)\(?\s*(?:(?:npx|time|xargs)\s+)?(?:\S*/)?(bats)(?:\s|$)|(?:^|\n)\(?\s*(?:(?:npx|time|xargs)\s+)?(?:\S*/)?(gotestsum)(?:\s|$)|\bgo\s+run\s+gotest\.tools/(gotestsum)\b|(?:^|[\s/])(playwright\s+test)\b|(?:^|[\s/$])(cabal)\s+(?:(?:v[12]|new)-)?test(?:\s|$)|(?:^|[\s/])(stack)\s+(?:--(?:stack-yaml|resolver|snapshot|compiler|work-dir|arch)\s+\S+\s+|-\S+\s+)*test(?:\s|$)|(?:^|[\s/])(stack)\s+(?:--(?:stack-yaml|resolver|snapshot|compiler|work-dir|arch)\s+\S+\s+|-\S+\s+)*build\s(?:[^\n]*\s)?--test(?:\s|$)|(?:^|[\s/])(dune)\s+(?:test|runtest|build\s(?:[^\n]*\s)?@@?(?:\S*/)?runtest)(?:\s|$)|(?:^|\n)\(?\s*(?:(?:time|xargs)\s+)?(?:lua(?:jit|\d[\d.]*)?\s+)?(?:\S*/)?(busted)(?:\s|$)|(?:^|[\s/])(luarocks)\s+(?:(?:--(?:lua-version|lua-dir|tree|project-tree|server|only-server|global-config|user-config)\s+\S+|-\S+)\s+)*test(?:\s|$)|\bhelm\s+unittest\b|\bdocker\s+run\b[^\n]*\s(helmunittest/helm-unittest)(?:[:@\s]|$)|(?:^|[\s/])(bazel)(?:isk)?\s+(?:-\S+\s+)*(?:test|coverage)(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)\bmvnw?\s[^\n]*-D(?:skipTests|maven\.test\.skip)(?:=true)?(?:\s|$)|\bgradlew?\s[^\n]*(?:-x|--exclude-task)[= ]?\s*test(?:\s|$)|\bcargo\s+test\b[^\n]*\s--no-run\b|\bcargo\s+nextest\s+(?:run|r)\b[^\n]*\s--no-run\b|\bcargo\s+(?:-\S+\s+)*miri\s+(?:test|nextest\s+(?:run|r))\b[^\n]*\s--no-run\b|\bgotestsum\s+tool\b|\btox\b[^\n]*(?:\s-e\s*|\s--envlist[= ]?)(?:lint|flake8|pylint|mypy|typing|types?|docs?|pre-commit|precommit|format|fmt|black|isort|ruff|style|pep8|build|package|packaging|release|publish|spell|codespell|bandit|security|safety|audit|manifest|readme|linkcheck|clean)(?:,(?:lint|flake8|pylint|mypy|typing|types?|docs?|pre-commit|precommit|format|fmt|black|isort|ruff|style|pep8|build|package|packaging|release|publish|spell|codespell|bandit|security|safety|audit|manifest|readme|linkcheck|clean))*(?:\s|$)|\bplaywright\s+test\b[^\n]*\s--list\b|\bhelm\s+unittest\s+--help\b|(?:^|[\s/])bazel(?:isk)?\s[^\n]*\s--(?:nobuild|build=(?:false|no|0))(?:\s|$)|(?:^|[\s/])hatch\s+test(?:\s+(?:[^\s-]\S*|-[^\s-]\S*|--\S+))*\s+(?:-s|--show)(?:\s|$)|(?:^|[\s/])nox(?:\s+(?:[^\s-]\S*|-[^\s-]\S*|--\S+))*\s+(?:-l|--list|--list-sessions|--install-only)(?:\s|$)|(?:^|[\s/])(?:rake|rails)\s(?:[^\n]*\s)?test:prepare\s*$|(?:^|[\s/$])cabal\s[^\n]*\s--dry-run(?:\s|$)|(?:^|[\s/])stack\s[^\n]*\s--(?:no-run-tests|only-dependencies|dependencies-only|only-snapshot|only-configure|dry-run)(?:\s|$)|(?:^|[\s/])busted\s(?:[^\n]*\s)?(?:-l|--list)(?:\s|$)|(?:^|[\s/])luarocks\s(?:[^\n]*\s)?test\s+(?:(?:--?)?[^-\s]\S*\s+)*(?:--prepare|-l|--list)(?:\s|$)|(?:^|[\s/$])(?:cabal|stack|dune|gleam|luarocks)\s[^\n&|;]*\s--help(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)[\x22\x27]?-Dmaven\.test\.failure\.ignore(?:=true)?[\x22\x27]?(?:\s|$)
  ```

### test-results-step-rule

- Rule `test-results-step-rule`, matched against an action or image a step uses.
- Grep for: `vstest`, `publishtestresults`, `junit`, `publish-unit-test-result-action`, `test-reporter`, `action-junit-report`, `test-summary`
- Matches:

  ```regex
  (?i)^(?:vstest|publishtestresults|junit|EnricoMi/(publish-unit-test-result-action)(?:/\w+)?|dorny/(test-reporter)|mikepenz/(action-junit-report)|(test-summary)/action)$
  ```

### Cypress

- Rule `cypress-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `cypress`, `cypress-io/github-action`
- Matches:

  ```regex
  (?i)\bcypress\s+run\b|cypress-io/github-action
  ```
- Advisory when its `runTests` input is `false`.
- Advisory when its `runTests` input is `0`.

### R CMD check

- Rule `r-cmd-check-rule`, matched against a run command.
- Grep for: `check`
- Matches:

  ```regex
  (?:^|[\s/])R\s+CMD\s+check(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|[\s\x22\x27(,])--(?:no-tests|install=(?:fake|no))(?:[\s\x22\x27),]|$)
  ```
- Advisory when its `error-on` input is `"never"`.
- Advisory when its `error-on` input is `'never'`.

### testthat

- Rule `testthat-rule`, matched against a run command.
- Grep for: `testthat::test_`
- Matches:

  ```regex
  \btestthat::test_(?:local|dir|package|check)\(
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  \bstop_on_failure\s*=\s*(?:FALSE|F)\b
  ```

### devtools::test

- Rule `devtools-test-rule`, matched against a run command.
- Grep for: `devtools::test(`
- Matches:

  ```regex
  \bdevtools::test\(
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  \bstop_on_failure\s*=\s*(?:TRUE|T)\b
  ```
- Unknown, rather than advisory, when the command matches:

  ```regex
  \b(?:stop|quit|q)\(
  ```

### Pkg.test

- Rule `julia-test-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `pkg.test(`, `runtests.jl`, `runtests.jl`, `julia-actions/julia-runtest`
- Matches:

  ```regex
  Pkg\.test\(|(?:^|[\s/])julia(?:\.exe)?\s[^\n]*?[\s/\x22\x27]runtests\.jl\b|\binclude\([^\n]*runtests\.jl\b|^julia-actions/julia-runtest$
  ```

### Pester

- Rule `pester-rule`, matched against a run command.
- Grep for: `invoke-pester`
- Matches:

  ```regex
  (?i)\binvoke-pester\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?i)(?:(?:^|\s)-CI(?::\$true)?|-EnableExit)(?:[\s\x22\x27]|$)
  ```
- To make it fail the build, add `-CI`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?i)invoke-pester\b
  ```

### Behat

- Rule `behat-rule`, matched against a run command.
- Grep for: `behat`
- Matches:

  ```regex
  (?:^|\s|\bbin/)behat(?:\.phar)?(?:\s|$)
  ```

### Codeception

- Rule `codeception-rule`, matched against a run command.
- Grep for: `codecept`
- Matches:

  ```regex
  (?:^|[\s/])codecept(?:\.phar)?\s+run(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--no-exit(?:\s|$)
  ```

### Molecule

- Rule `molecule-rule`, matched against a run command.
- Grep for: `molecule`
- Matches:

  ```regex
  (?:^|[\s/])molecule\s+(?:-\S+\s+)*test(?:\s|$)
  ```

### prove

- Rule `prove-rule`, matched against a run command.
- Grep for: `prove`
- Matches:

  ```regex
  (?m)^(?:carton\s+exec\s+(?:--\s+)?|perl\s+(?:-\S+\s+)*)?(?:\S*/)?prove(?:\s|$)
  ```

### behave

- Rule `behave-rule`, matched against a run command.
- Grep for: `behave`, `behave`
- Matches:

  ```regex
  (?:^|\s|\bbin/)behave(?:\s|$)|(?:^|\s)-m\s?behave(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s|\bbin/|-m)behave\s(?:.*\s)?(?:--dry-run|-d)(?:\s|$)
  ```

### Cucumber

- Rule `cucumber-rule`, matched against a run command.
- Grep for: `cucumber`
- Matches:

  ```regex
  (?:^|\s|\bbin/)cucumber(?:-js)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s|\bbin/)cucumber(?:-js)?\s(?:.*\s)?(?:--dry-run|-d)(?:\s|$)
  ```

## Suggested when the category has no tooling

- [JUnit](https://github.com/junit-team/junit-framework) (Java): A popular testing framework for Java applications.
- [pytest](https://github.com/pytest-dev/pytest) (Python): A powerful testing tool for Python projects.
- [Mocha](https://github.com/mochajs/mocha) (JavaScript): A feature-rich JavaScript test framework for Node.js.
- [Testify](https://github.com/stretchr/testify) (Go): An assertion and mocking toolkit that builds on Go's built-in testing package.
- [RSpec](https://github.com/rspec/rspec) (Ruby): A behaviour-driven development test framework for Ruby.
- [PHPUnit](https://github.com/sebastianbergmann/phpunit) (PHP): The de facto standard unit testing framework for PHP.
- [xUnit.net](https://github.com/xunit/xunit) (C#): A free, open-source unit testing tool for .NET projects.
