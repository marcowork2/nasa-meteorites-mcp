# Contributing

1. Start from an issue. A story has a reason, testable acceptance criteria and
   what is out of scope.
2. Work on a branch: `feat/<issue>-<slug>`, `fix/…` or `chore/…`.
3. Run `make` before you push. It needs Go and
   [golangci-lint](https://golangci-lint.run) v2.
4. Use [Conventional Commits](https://www.conventionalcommits.org) that name the
   issue, for example `feat(server): add statistics (#6)`.
5. Open a pull request. The `quality-gate` check must be green.

## Rules for the code

- `internal/meteorite` does no input or output.
- An unknown value is `nil`, never zero. A dropped value gets a note.
- Tests use fake sources. Only `make test-live` uses the network.
- A new dependency needs a reason in the pull request.
- A choice that is hard to undo gets a
  [decision record](docs/architecture/decisions).

## Releases

Push a tag such as `v0.2.0` on `main`. The release workflow does the rest.
