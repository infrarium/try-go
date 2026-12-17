#!/usr/bin/env bash
# Record one demo tape.
#
#   demos/record.sh selector
#
# Everything visible in a recording -- the part the audience watches --
# is in the tape. Everything else -- copying the binary, seeding the
# bucket, cloning -- happens here, before vhs starts.
#
# One thing still has to live in the tape: a shell function cannot be
# inherited from the environment, only sourced. The wrapper runs
# `clear` as its last step so that by the time the bash repaint
# finishes, the staging line is gone from the screen.
#
# All staging lives under /tmp/trygo-demo. Nothing outside it is read
# or written, so recording never touches a real tries directory.

set -euo pipefail

name="${1:?usage: record.sh <tape-name>}"
root="$(cd "$(dirname "$0")/.." && pwd)"
stage=/tmp/trygo-demo

# Preflight. Every check runs before any staging work, so a missing or
# too-old tool fails in under a second instead of after building a
# binary and seeding a bucket.
#
# The checks are not all unconditional. ffmpeg and the mise/vhs pair
# apply either way. ttyd only applies when vhs comes from PATH
# directly, because `mise exec` puts the pinned ttyd on the child's
# PATH by itself -- see the resolution below.
preflight_failed=0

# ffmpeg is a system dependency that mise does not manage, so it has
# to be looked for in the parent shell -- mise's child PATH is not the
# place to find it.
if ! command -v ffmpeg >/dev/null 2>&1; then
    echo "ffmpeg not found on PATH." >&2
    echo "vhs shells out to ffmpeg to encode the recording, so it is" >&2
    echo "needed even when vhs itself is available." >&2
    echo "Install it with your system package manager, e.g." >&2
    echo "  sudo pacman -S ffmpeg      (Arch)" >&2
    echo "  sudo apt install ffmpeg    (Debian/Ubuntu)" >&2
    preflight_failed=1
fi

# Either mise, which can supply the pinned vhs and ttyd, or a vhs
# that is already on PATH. Without either there is nothing to record
# with.
if ! command -v mise >/dev/null 2>&1 && ! command -v vhs >/dev/null 2>&1; then
    echo "neither mise nor vhs found on PATH." >&2
    echo "vhs is what records the tape, and mise is what installs the" >&2
    echo "pinned vhs and ttyd that it needs." >&2
    echo "Install them with:" >&2
    echo "  mise install" >&2
    preflight_failed=1
fi

# Resolution. mise first: it puts the pinned vhs and ttyd on the
# child's PATH whether or not the shell was activated. The bare vhs is
# the fallback for someone running without mise at all.
vhs_cmd=()
if command -v mise >/dev/null 2>&1; then
    vhs_cmd=(mise exec -- vhs)
else
    vhs_cmd=(vhs)

    # ttyd is the web terminal vhs drives, and only this branch has to
    # care about it: `mise exec` supplies the pinned ttyd on the
    # child's PATH whether or not the shell was mise-activated, so
    # checking for it here would fail someone who ran `mise install`
    # but never `mise activate`.
    #
    # Presence is not enough either. vhs 0.12.1 refuses to run against
    # anything older than 1.7.2, and a stale ttyd would only be found
    # out at the record call -- after the binary has been built and the
    # bucket seeded, which is the cost the preflight exists to avoid.
    #
    # The floor is the ttyd version mise.toml pins. Keep the two in
    # step.
    ttyd_min=1.7.2
    if ! command -v ttyd >/dev/null 2>&1; then
        echo "ttyd not found on PATH." >&2
        echo "vhs drives a ttyd web terminal to record the tape and refuses" >&2
        echo "to run without it, so it is needed when vhs comes from PATH" >&2
        echo "directly." >&2
        echo "Install it with:" >&2
        echo "  mise install              (installs the pinned ttyd)" >&2
        echo "  sudo pacman -S ttyd       (Arch)" >&2
        echo "  sudo apt install ttyd     (Debian/Ubuntu)" >&2
        preflight_failed=1
    else
        # `ttyd --version` prints "ttyd version 1.7.2". The extraction
        # is allowed to come up empty: an unreadable version is a
        # failure of this check, not a reason to abort the script with
        # no message at all.
        have=$(ttyd --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1) || true
        if [ -z "$have" ]; then
            echo "could not determine the ttyd version." >&2
            echo "vhs needs ttyd $ttyd_min or newer and this script cannot" >&2
            echo "check that for you, so it stops here instead of failing" >&2
            echo "inside vhs, after the binary is built and the bucket seeded." >&2
            preflight_failed=1
        else
            # sort -V orders the two versions by version, so the older
            # one comes first: the floor is met only when the floor is
            # that first line. The sorted pair is captured before it is
            # split, because a `head -1` at the end of that pipe closes
            # it early, sort may take SIGPIPE, and pipefail would then
            # turn the comparison into a failure.
            sorted=$(printf '%s\n%s\n' "$ttyd_min" "$have" | sort -V)
            lowest=$(head -n1 <<<"$sorted")
            if [ "$lowest" != "$ttyd_min" ]; then
                echo "ttyd $have is too old: vhs needs $ttyd_min or newer." >&2
                echo "vhs refuses to run against an older ttyd, and it would" >&2
                echo "only find out at the record call, after this script has" >&2
                echo "already built a binary and seeded a bucket." >&2
                echo "Upgrade it with:" >&2
                echo "  mise install              (installs the pinned ttyd $ttyd_min)" >&2
                echo "  sudo pacman -S ttyd       (Arch)" >&2
                echo "  sudo apt install ttyd     (Debian/Ubuntu)" >&2
                preflight_failed=1
            fi
        fi
    fi
fi

if [ "$preflight_failed" -ne 0 ]; then
    exit 1
fi

# Entries a list demo needs. Staged by name so no recording depends
# on what happens to exist on the machine.
seed_bucket() {
    mkdir -p "$stage/tries/2026-10-19-cctv-viewer" \
             "$stage/tries/2026-10-11-youtube-dl" \
             "$stage/tries/2026-09-21-teral-usp" \
             "$stage/tries/2026-07-04-a-quite-long-project-name" \
             "$stage/tries/no-date-prefix"
}

# A git repo with one commit, for the worktree demo.
seed_repo() {
    git init -q "$stage/repo"
    git -C "$stage/repo" -c user.email=demo@example.com -c user.name=demo \
        commit -q --allow-empty -m init
}

# A real clone, for the pull-request demo. Hello-World is tiny and
# has pull request 1, which the pr demo fetches.
seed_clone() {
    git clone -q https://github.com/octocat/Hello-World "$stage/repo"
}

install_wrapper() {
    # The wrapper is produced by `try-go init` and then augmented with
    # cd, PS1 (which includes `\w` so the audience sees the cwd) and
    # clear. After sourcing, the screen is empty and the prompt shows
    # the new working directory.
    TRY_PATH="$stage/tries" "$stage/bin/try-go" init \
        > "$stage/wrapper.sh" 2>/dev/null
    cat >"$stage/wrapper.sh.tmp" <<EOF
cd "$stage"
$(cat "$stage/wrapper.sh")
PS1='\\w > '
export PS1
clear
EOF
    mv "$stage/wrapper.sh.tmp" "$stage/wrapper.sh"
}

rm -rf "$stage"
mkdir -p "$stage/bin" "$stage/tries"
cp "$root/try-go" "$stage/bin/"

case "$name" in
    selector|rename|graduate|delete) seed_bucket ;;
    worktree)                          seed_repo ;;
    pr)                                seed_clone ;;
esac

install_wrapper

# Record from the repo root so the tape's relative Output path lands
# in demos/. PATH exposes the binary, TRY_PATH points at the scratch
# bucket. The tape path is quoted, so the command has to be an array
# rather than a string.
PATH="$stage/bin:$PATH" TRY_PATH="$stage/tries" "${vhs_cmd[@]}" "$root/demos/$name.tape" >/dev/null

rm -rf "$stage"
