#!/usr/bin/env bash
# Starts the shared Postgres the integration tests run against, or reuses it
# when it is already up, waits until it accepts connections, and prints its
# URL. lib/go/testdb reads that URL from TEST_DATABASE_URL and creates one
# database per test binary on this server, so parallel packages never truncate
# each other's rows. `just test-db`, `just test-all` and CI
# (.github/actions/go/test) all run this, so the steps live here once.
#
# usage: tools/test-db.sh        start (or reuse) and print the URL
#        tools/test-db.sh down   remove the container
#
# TEST_DB_PORT overrides the host port (default 55432, clear of compose's
# 5432-5435).
set -euo pipefail

name=thetree-testdb
port="${TEST_DB_PORT:-55432}"
image=postgres:18-alpine

if [ "${1:-}" = "down" ]; then
	docker rm -f "$name" >/dev/null 2>&1 || true
	exit 0
fi

if [ -z "$(docker ps -q --filter "name=^${name}$")" ]; then
	docker rm -f "$name" >/dev/null 2>&1 || true
	# fsync off and tmpfs data: the data is thrown away, so durability only
	# costs time.
	docker run -d --name "$name" \
		-e POSTGRES_USER=testdb -e POSTGRES_PASSWORD=testdb -e POSTGRES_DB=testdb \
		-p "127.0.0.1:${port}:5432" \
		--tmpfs /var/lib/postgresql \
		"$image" -c fsync=off -c synchronous_commit=off -c full_page_writes=off -c max_connections=300 >/dev/null
fi

# pg_isready over TCP: the entrypoint's temporary initdb server only listens
# on the unix socket, so the first TCP answer is the real server.
for _ in $(seq 1 60); do
	if docker exec "$name" pg_isready -h 127.0.0.1 -U testdb -d testdb -q; then
		echo "postgres://testdb:testdb@127.0.0.1:${port}/testdb?sslmode=disable"
		exit 0
	fi
	sleep 1
done
echo "test-db: postgres did not become ready in 60s" >&2
docker logs --tail 20 "$name" >&2 || true
exit 1
