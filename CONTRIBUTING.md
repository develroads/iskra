# Contributing to iskra

**A fix, a test or a better sentence: just send it.** New API or behaviour: an accepted [proposal](https://github.com/develroads/iskra/issues/new/choose) first, so that nobody's work is thrown
away. Every issue gets an answer; we name no time.

What we ask of a pull request:

- a test that fails without the change;
- if a user can notice it, a sentence that tells them, as a file in `.changes/` ([how](.changes/README.md)), or in the pull request, and we make the file;
- `go test ./...`.

A commit that adds, mends or speeds something up says why: a sentence or two under its subject, or a last line that names the issue, `Fixes: #42` or `Refs: #42`. Nothing checks a pull request's title or its branch's name: what lands is one commit, and its message we write from yours. A pull request lands as one commit with your name on it.

An issue holds one problem: the version, and the smallest program that shows it. A proposal says what you could not do, seen and not imagined. An issue that waits for
an answer of yours closes after 14 days, and opens again with one.

## AI

AI is welcome, by the same rules for everybody: you have read every line and can explain it; you write the description and the answers yourself; you answer for what you send.
No agents that act alone. What ignores this is closed without review. You may name the tool that helped, in the pull request or as a trailer (`Assisted-by:`,
`Co-Authored-By:`); we keep that line.

We build with AI tools and welcome contributions made with them. What counts here is not who typed a line but what holds it: a test that fails without it, a number with its raw data, a fuzz target for every
parser, a release that can be checked from end to end. A maintainer decides what goes in and answers for it.

## For who works here

`.githooks/install`, once a clone, installs git's hooks, beside any you have. They hold a branch to `<type>/<scope>/<slug>`, such as `fix/repo/i42-lost-key` (a number before the slug is asked for only where specs are in `docs/specs`), and a commit to
[Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), and say what is wrong and what to do. None of this is asked of a pull request: where the hooks' tool, roads, cannot be had, they say so and let you go on. `.githooks/roads land <branch>` brings a reviewed branch into `trunk`, as one commit.

Vulnerabilities: [SECURITY.md](SECURITY.md), never an issue. Your contribution is under this repository's licence, by GitHub's own terms; there is nothing to sign.

<!-- roads writes what is above. What is this repository's own goes below, and roads leaves it alone. -->

## What is iskra's own

**roads is not public yet.** It is the tool behind the hooks and `.githooks/roads`, and you do not need it. The hooks are not needed for a pull request either. If you did install them, they say
that they checked nothing and let you go on; `moon run iskra:check` leaves its question about changesets out; and a changeset can be written by hand ([how](.changes/README.md)).

Being without roads, without Go or without a network is all that the hooks let pass. Anything else stops the commit and says why. A Go older than `tools/roads/go.mod` asks for is one: take a newer
[Go](https://go.dev/dl), which iskra needs as well, or commit with `git commit --no-verify`.

**To run what we run**, with the versions pinned by [proto](https://moonrepo.dev/proto) and the tasks of [moon](https://moonrepo.dev):

    proto install                # the pinned toolchain
    moon run iskra:check         # a few minutes: tests, API, allocations, every platform built
    moon run iskra:check-full    # the race detector and fuzzing too: long, and you need not

`go test ./...` alone needs Go and nothing else. `check` finds a new allocation, a changed API or a platform that no longer builds, and says what to do.

**What a change has to keep** is in [docs/design.md](docs/design.md#what-a-change-has-to-keep), with what is left out on purpose and why. In short:

- The root module has no requirements, ever. Tools live in the nested `tools/` module.
- Hot paths make 0 allocations, counted by `internal/allocs` in a test (one in 1,500 frames is found, a much rarer one may not be), with a `Benchmark*` beside it. Heap escapes, bounds checks, hot functions (`//iskra:hot`) and the exported API are held to
  committed lists; `scripts/<name> -update` changes one, with the reason in the commit.
- A claim of speed or size comes with numbers in `docs/numbers/`: native builds, the machine and its load, before and after from the same run. `moon run iskra:bench` runs the benchmarks.
- Every parser of untrusted bytes has a `Fuzz*` target, run at `-parallel 4`.
- Nothing of one program in the library: no names, files or hosts of who uses it.
- Learn from permissively licensed code, and say so in [docs/design.md](docs/design.md#sources), with its licence beside what was taken. Code under a licence that restricts who may use it or for what, or that
  binds what is made from it (the GPL), is not a source for iskra, whether read by you or by a tool.
