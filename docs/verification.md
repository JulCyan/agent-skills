# Verification

The acceptance suite checks these boundaries:

- the public-content scanner checks the working tree, exact Git index blobs,
  tracked paths, and Git metadata and returns `PASS`;
- Node launcher and installation-governance tests pass;
- all complete Go module test suites pass;
- all POSIX wrappers pass shell syntax validation;
- every OpenSpec change passes strict validation;
- `npx skills@1.5.21 add . --list` exposes the expected product Skills only;
- a tracked Git archive copy-installs each Skill into a disposable consumer
  and verifies the installed folder hashes against the generated lock;
- the installed locale checker compares the two bundled translations outside
  the repository. Its tests cover scoped keys, placeholder counts, invalid
  inputs, diagnostic limits and read-only behavior.
- the installed custom data wrapper runs `--help`. A separate copied instance
  plans and inspects synthetic snapshot changes and rejects their execution;
- the installed media wrapper runs `--help`, JSON `doctor`, `plan`, and
  `inspect` outside the repository;
- the installed theme template wrapper runs `--help` outside the repository
  without creating runtime evidence;
- the installed web performance wrapper runs `--help`, JSON `doctor`, and
  `profiles list` from a caller cwd outside the provider without invoking
  `engine setup` or creating a measurement bundle.

Run the full acceptance entrypoint:

```bash
npm test
```

These checks do not perform a real remote mutation, measure a real target URL,
publish a Release, prove CI execution, or establish field/RUM/CrUX or
production behavior. Web performance acceptance of a real target separately
requires five-run evidence under an explicit protocol; that evidence stays
outside Git.

User-facing installation examples intentionally use unpinned `npx skills` so
consumers receive supported fixes. Discovery and the full installation suite
pin `skills@1.5.21` for version 1 project locks. A separate copy-install
test uses `skills@1.10.1` to verify version 2 locks, text line endings,
binary content and drift without modifying the generated lock.
