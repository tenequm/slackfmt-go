#!/usr/bin/env bash
# Blocks real Slack identifiers from entering this repository, which is public.
# Examples must use the placeholders listed in ALLOWED_IDS.
#
# Optionally also blocks workspace-specific terms - organisation names, ticket
# prefixes, internal hosts - listed one per line in an untracked .private-terms.
#
# Usage: check-private-data.sh [file...]   (no arguments: scan tracked files)

set -uo pipefail

# Placeholder ids the docs and tests are allowed to contain.
ALLOWED_IDS='^(U0123456789|U0987654321|W0123456789|S0123456789|S0987654321|C0123456789|D0123456789|T0123456789)$'

# A Slack id is uppercase alphanumeric, 9-13 characters, and carries a digit.
# The digit requirement is what keeps ordinary words such as CONTRIBUTING out.
ID_PATTERN='[UWSCGDTB][A-Z0-9]{8,12}'

# Workspace-specific terms live in an untracked .private-terms (one extended
# regex per line, '#' comments ignored) so this repository never has to name
# the things it is protecting. See .private-terms.example.
PRIVATE_TERMS=''
if [ -f .private-terms ]; then
    PRIVATE_TERMS=$(grep -vE '^[[:space:]]*(#|$)' .private-terms | paste -sd '|' - || true)
fi

self="${BASH_SOURCE[0]##*/}"

# bash 3.2 compatible throughout: macOS ships 3.2 as /bin/bash, which has no
# `mapfile` and treats "${arr[@]}" on an empty array as unbound under `set -u`.
files=()
if [ "$#" -gt 0 ]; then
    for arg in "$@"; do
        files+=("$arg")
    done
else
    while IFS= read -r tracked; do
        files+=("$tracked")
    done < <(git ls-files)
    if [ "${#files[@]}" -eq 0 ]; then
        echo "no tracked files found - is this a git repository?" >&2
        exit 1
    fi
fi

status=0
for f in ${files[@]+"${files[@]}"}; do
    [ -f "$f" ] || continue
    # This script necessarily spells the terms it looks for.
    [ "${f##*/}" = "$self" ] && continue

    # `|| true` throughout: a grep that matches nothing exits 1, and callers
    # run this under `set -e`.
    ids=$(grep -oE "$ID_PATTERN" "$f" 2>/dev/null | grep -E '[0-9]' | grep -vE "$ALLOWED_IDS" | sort -u || true)
    if [ -n "$ids" ]; then
        echo "$f: real-looking Slack id(s): $(echo "$ids" | tr '\n' ' ')" >&2
        status=1
    fi

    terms=""
    if [ -n "$PRIVATE_TERMS" ]; then
        terms=$(grep -oniE "$PRIVATE_TERMS" "$f" 2>/dev/null | sort -u -t: -k2 || true)
    fi
    if [ -n "$terms" ]; then
        while IFS= read -r hit; do
            echo "$f:${hit%%:*}: private reference: ${hit#*:}" >&2
        done <<< "$terms"
        status=1
    fi
done

if [ "$status" -ne 0 ]; then
    echo >&2
    echo "This repository is public. Replace the above with placeholders" >&2
    echo "(U0123456789, @Jane Doe, @example-team, #general, TICKET-123)." >&2
fi
exit "$status"
