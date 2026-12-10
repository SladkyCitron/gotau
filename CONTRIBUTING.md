# Contributing to GoTAU

GoTAU is an open-source project, and contributions are welcome!

Whether you're a developer, a designer, a music producer, or just someone who wants to help improve the project, there are many ways to contribute.

## Filing an issue

If you find a problem or have a feature request, please check whether an existing issue already covers it. If not, feel free to open a new issue on GitHub.

Except for trivial changes, such as fixing typos, please create an issue before submitting a contribution.

## Following the Go convention

Please follow the Go convention like [Effective Go](https://golang.org/doc/effective_go.html).

Format your code using `gofmt` and ensure it passes `golangci-lint`.

## Conventions for commit messages

We use [Conventional Commits](https://www.conventionalcommits.org) for commit messages. Please follow the rules when writing commit messages.

## Conventions for unit tests

The project uses [testify](https://github.com/stretchr/testify) for unit tests.

Unit tests must be located in the same directory as the code they test, using
the `_test` package suffix and `_test.go` file suffix.

For example, the unit tests for `foo.go` in package `foo` should be placed
in `foo_test.go` and use the `foo_test` package.
