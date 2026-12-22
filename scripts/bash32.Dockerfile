# bash 3.2, macOS's default, and git: `make hooks-bash32` runs the hook and script tests in it. No GNU coreutils
# (busybox's tools), as the hooks don't need them.
FROM bash:3.2.57
RUN apk add --no-cache git
# The first bash on PATH is the one the hooks' #!/usr/bin/env bash finds.
RUN bash -c '[[ "$BASH_VERSION" == 3.2.* ]]'
