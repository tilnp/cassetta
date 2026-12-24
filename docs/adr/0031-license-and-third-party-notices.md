# 0031. MIT license and third-party notices

- **Status:** Accepted
- **Date:** 2026-12-24

## Context

The repository goes public with v0.1.0, and a Docker image is published with it. Without a license nobody may use the code.
The image holds other people's code: Go modules and the Go runtime in the binary, npm packages in the web bundle. Most of
their licenses ask for the same thing: whoever distributes the code, also compiled, passes on the copyright notice and the
license text.

## Decision

- **Cassetta is MIT-licensed** (owner, 2026-12-23): `LICENSE`, "Copyright (c) 2026 Tilen Pokorn".
- **`THIRD_PARTY_NOTICES`** in the repository root lists what is shipped, with every license and notice text in full. It is
  generated (`make notices`, `internal/gen/notices`), never edited by hand:
  - the Go modules linked into the binary, for amd64 and arm64, not the whole module graph, and the Go toolchain, whose
    runtime and standard library are in every Go binary;
  - the npm packages in the web bundle, as the bundler reports them, and the build tools that put code of their own into it.
    Rolldown's list of the projects its code derives from goes in whole (owner, 2026-12-24), and its licenses are checked too.
- **Only these licenses may be shipped** (owner, 2026-12-24): MIT, BSD-2-Clause, BSD-3-Clause, ISC, Apache-2.0, 0BSD,
  CC0-1.0, Unlicense, BlueOak-1.0.0, and SQLite's public-domain dedication. The generator recognises a license by its text, not
  by what a package claims. Another license, a text it doesn't recognise and a dependency without a text are errors. A new
  license is the owner's decision, recorded here.
- **`make check` fails while the file is stale:** a test generates it again and compares. So a new or updated dependency can't be
  shipped without its notice.
- **The image holds both files** in `/licenses/`. What comes with the base image (distroless) keeps its own notices in
  `/usr/share/doc` there.
- **Tools that aren't shipped** (linters, test libraries, Playwright) aren't listed.
- **No code is adapted from Koito** or another project. If that changes, the adapted files keep their notice and are listed.

## Consequences

- A dependency update usually changes `THIRD_PARTY_NOTICES`: run `make notices` and commit the result with it.
- A license that asks for more than its notice, such as a copyleft one, can't slip in through an update.
