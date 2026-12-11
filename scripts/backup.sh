#!/usr/bin/env bash
set -euo pipefail
umask 077

if (( $# < 1 || $# > 2 )); then
    printf 'Usage: %s BACKUP_DIRECTORY [COMPOSE_PROJECT]\n' "$0" >&2
    exit 2
fi

project_args=()
if [[ -n ${2:-} ]]; then
    project_args=(-p "$2")
fi
repo_dir=$(cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p -- "$1"
backup_dir=$(cd -- "$1" && pwd)
timestamp=$(date -u +%Y%m%dT%H%M%SZ)
partial=$(mktemp "$backup_dir/.mahjong-score-$timestamp-XXXXXX")
trap 'rm -f -- "$partial"' EXIT

docker compose "${project_args[@]}" -f "$repo_dir/compose.yaml" exec -T app /mahjong-score backup > "$partial"
test -s "$partial"
backup_path="$backup_dir/mahjong-score-$timestamp-${partial##*-}.db"
mv -- "$partial" "$backup_path"
printf '%s\n' "$backup_path"
