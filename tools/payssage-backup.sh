#!/usr/bin/env bash
# Copies Payssage's database to an encrypted file, and back.
#
# usage: tools/payssage-backup.sh save <file>
#            DATABASE_URL and BACKUP_PUBLIC_KEY say what to copy, and who can
#            read the copy.
#        tools/payssage-backup.sh restore <file> <private key file>
#            DATABASE_URL is an empty database to restore into.
#        tools/payssage-backup.sh practice
#            Copies DATABASE_URL, restores it into a throwaway Postgres on this
#            computer, and checks that every table has the same rows.
#
# Needs docker and age. Use Neon's direct address, not the pooled one.
set -euo pipefail

image=postgres:19-alpine

# The address goes through the environment, so it isn't in the process list.
pg() { docker run --rm -i --network host -e DATABASE_URL "$image" sh -c "$1"; }

save() {
	local file="$1"
	echo "copying the database..." >&2
	if ! pg 'pg_dump --format=custom --no-owner --no-privileges "$DATABASE_URL"' | age -r "$BACKUP_PUBLIC_KEY" >"$file"; then
		rm -f "$file" # half a copy is worse than none
		echo "the copy failed" >&2
		return 1
	fi
	echo "saved $(wc -c <"$file") encrypted bytes" >&2
}

restore() {
	local file="$1" key="$2" tables
	tables="$(pg "psql -At \"\$DATABASE_URL\" -c \"SELECT count(*) FROM pg_tables WHERE schemaname = 'public'\"")"
	if [ "$tables" != 0 ]; then
		echo "that database has $tables tables; restore into an empty one" >&2
		return 1
	fi
	echo "restoring..." >&2
	age -d -i "$key" "$file" | pg 'pg_restore --no-owner --no-privileges --exit-on-error --single-transaction -d "$DATABASE_URL"'
	echo "restored" >&2
}

# How many rows each table has.
rows() {
	pg "psql -At \"\$DATABASE_URL\" -c \"SELECT tablename, (xpath('/row/n/text()', query_to_xml(format('SELECT count(*) AS n FROM public.%I', tablename), false, true, '')))[1] FROM pg_tables WHERE schemaname = 'public' ORDER BY 1\""
}

practice() {
	local dir name=payssage-backup-practice port=55439
	dir="$(mktemp -d)"
	trap "docker rm -f $name >/dev/null 2>&1; rm -rf '$dir'" EXIT
	age-keygen -o "$dir/key" 2>/dev/null
	BACKUP_PUBLIC_KEY="$(age-keygen -y "$dir/key")"
	rows >"$dir/before"
	save "$dir/copy.age"
	docker run -d --name "$name" -e POSTGRES_PASSWORD=practice -p "127.0.0.1:$port:5432" "$image" >/dev/null
	export DATABASE_URL="postgres://postgres:practice@127.0.0.1:$port/postgres?sslmode=disable"
	echo "waiting for the empty database..." >&2
	for _ in $(seq 1 30); do
		docker exec "$name" pg_isready -h 127.0.0.1 -q && break
		sleep 1
	done
	restore "$dir/copy.age" "$dir/key"
	rows >"$dir/after"
	diff "$dir/before" "$dir/after" >&2 || { echo "the restored database is different" >&2; return 1; }
	echo "the same rows in all $(wc -l <"$dir/after") tables" >&2
}

case "${1:-}" in
save) save "$2" ;;
restore) restore "$2" "$3" ;;
practice) practice ;;
*)
	sed -n '4,14s/^# \{0,1\}//p' "$0" >&2
	exit 2
	;;
esac
