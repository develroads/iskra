# Releases

A release is a signed tag `vX.Y.Z` on `trunk`. Go's module proxy, its checksum database and pkg.go.dev take it from there, and keep it: a tag is never moved, and a bad version is withdrawn by a
`retract` line in the next one. Only the root module is released. There are no binaries, since a library has none.

## Check a release yourself

You need nothing of ours but the repository.

**That we signed it.** The keys that may sign are in [release-signers](release-signers), an address and a public SSH key a line:

    git clone https://github.com/develroads/iskra && cd iskra
    git -c gpg.format=ssh -c gpg.ssh.allowedSignersFile=docs/release-signers verify-tag v0.1.0
    git cat-file tag v0.1.0 | sed -n 1,4p        # the name in it is that version's

`Good "git" signature` and the address of that file are what you want to see. The file is as trustworthy as the clone it comes from: compare the key with that of an earlier clone, if you have one.

**That Go gives you the same code.**

    go mod download -json github.com/develroads/iskra@v0.1.0

`Origin.Hash` in the answer is the commit that `git rev-parse 'v0.1.0^{commit}'` names. Go has compared `Sum` with its public checksum database, which nobody can change afterwards, us included.

**That it runs.** This prints `hello, 火花: 4 cells wide`:

    go run github.com/develroads/iskra/examples/hello@v0.1.0

## Versions

[Semantic Versioning](https://semver.org/spec/v2.0.0.html), found from the [changesets](../.changes/README.md) and not chosen: before v1.0.0 what breaks or is added raises the middle number, all else the last. What breaks
is marked **Breaking** in the [changelog](../CHANGELOG.md). A tool compares the API with the last release's and refuses a version that says less than what has changed. Only the newest version is supported.

iskra asks for the Go version in its `go.mod`, by its minor version: any release of Go 1.27.

## For maintainers

Releases are made with `roads`, at the version that `tools/roads` pins; `.githooks/roads` runs it. [Its settings](../roads.json) say what a release has to pass.

| | Command | What it does |
|---|---|---|
| 1 | `.githooks/roads release status` | the next version and its changelog, and what has passed for this code |
| 2 | `.githooks/roads release prepare` | a branch in a worktree of its own: the changelog's section, the changesets gone |
| 3 | read `CHANGELOG.md` there, whole | words are what no tool checks |
| 4 | `.githooks/roads release check vX.Y.Z` | there: the API, `go.mod`, known vulnerabilities, the example, `check-full`, then 10 minutes of fuzzing for each target: some four hours. It may be stopped, and goes on where it was |
| 5 | `.githooks/roads land` that branch | one commit on `trunk`, with the tree that was checked. The checks on GitHub have to be green on that very commit |
| 6 | `.githooks/roads release tag vX.Y.Z` | shows what it would do and what is in the way. With `ROADS_RELEASE_APPROVED=vX.Y.Z` before it, it signs, pushes the tag and makes the page on GitHub |
| 7 | `.githooks/roads release verify vX.Y.Z` | the checks above, from an empty module cache |

The variable stops accidents. It is no approval: a tag cannot be taken back, so whoever owns the repository decides each one. Signer and committer use an address of `release-signers`, since both are public for good.

The page is made by step 6, from the machine that signed, and by no workflow: no workflow of this repository may write to it. If the page could not be made, `roads release page vX.Y.Z` makes it from the same tag.
