# Security Policy

## Reporting a Vulnerability

Please **do not** open a public issue for security problems.

Report vulnerabilities through GitHub's
[private vulnerability reporting](https://github.com/koizuka/ai-pace/security/advisories/new).
Describe the issue, the affected revision and how to reproduce it.

This is a personal project maintained in spare time, so please allow reasonable
time for a fix before any public disclosure.

## Supported Versions

Only the latest commit on `main` is supported. Run `ai-pace update` to install it.

## Scope

ai-pace is a local command-line tool. It runs provider CLIs that you have
already signed in to, and can query a LiteLLM proxy with a key read from an
environment variable. `ai-pace update` builds and installs the latest `main`
from this repository.

Examples worth reporting:

- Exposure of the LiteLLM key, such as sending it to an unintended host or
  writing it to a file or to the output.
- Command execution or terminal escape injection caused by provider output,
  configuration or cached data.
- A way to make `ai-pace update` install code from anywhere other than the
  requested revision of this repository.
- Supply-chain weaknesses in the dependencies or GitHub Actions workflows.

`ai-pace update --pr NUMBER` builds and installs code from that pull request.
Use it only for pull requests you trust; running untrusted code this way is
expected behavior, not a vulnerability.
