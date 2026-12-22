#!/usr/bin/env sh
# Apply the database migrations in migrations/ with the api binary.
#
#   ./scripts/migrate.sh [-config configs/config.yaml]
#
# The database URL, username and password come from the environment (DATABASE_URL or
# DB_HOST/DB_PORT/DB_NAME, plus DB_USERNAME and DB_PASSWORD); a .env file in the
# repository root is read too. See .env.example.
set -eu

cd "$(dirname "$0")/.."

if [ -x bin/api ]; then
	exec ./bin/api migrate "$@"
fi
exec go run ./cmd/api migrate "$@"
