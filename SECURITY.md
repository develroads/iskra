# Security

Report a vulnerability privately, through [GitHub's form](https://github.com/develroads/iskra/security/advisories/new), never in an issue. A first answer comes within 14 days. We ask for up to
90 days of silence while a fix is made; then the fix, the advisory and your name, if you want it there, are published together.

The newest version is supported, and no older one. A fix is a new version, with a line under *Security* in the changelog.

<!-- roads writes what is above. What is this repository's own goes below, and roads leaves it alone. -->

iskra reads untrusted bytes: command lines, terminal input and replies, log lines, MCP's JSON-RPC. What counts as a vulnerability:

- a panic on any input, or unbounded time or memory;
- a control or escape byte of outside text reaching the terminal through a drawing or sanitizing function;
- a secret prompt that echoes, or a terminal left in raw mode after an exit iskra can catch;
- an effect run by the agent layer without the consent its command declares.

A fix is reported to Go's vulnerability database too, so that `govulncheck` tells who is affected. How to check that a release is ours: [docs/releasing.md](docs/releasing.md).
