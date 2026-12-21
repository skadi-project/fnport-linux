#!/bin/sh
# Shared Go sources and embedded licenses live in the desktop module.
set -eu
cd "$(dirname "$0")/../windows"
export FNPORT_TARGET=linux
exec sh ./build.sh "$@"
