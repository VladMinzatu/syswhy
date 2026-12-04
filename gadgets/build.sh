#!/bin/sh
# Pulls, verifies and exports the gadgets in upstream.txt into an OCI layout
# at $1. Runs in the Dockerfile's gadgets stage, with ig on PATH and the IG
# version from go.mod in $IG_VERSION.
set -eu
out=$1
refs=""
for line in $(grep -v '^#' "$(dirname "$0")/upstream.txt"); do
	ref=ghcr.io/inspektor-gadget/gadget/${line%@*}:$IG_VERSION
	pinned=${line#*@}
	# `ig image pull` doesn't verify signatures; `ig image verify` does.
	pulled=$(ig image pull "$ref" 2>&1 | sed -n 's/^Successfully pulled .*@//p')
	if [ "$pulled" != "$pinned" ]; then
		echo "gadget $ref has digest '$pulled', pinned $pinned" >&2
		exit 1
	fi
	ig image verify "$ref"
	refs="$refs $ref"
done
ig image export $refs /tmp/gadgets.tar
mkdir -p "$out"
tar xf /tmp/gadgets.tar -C "$out"
