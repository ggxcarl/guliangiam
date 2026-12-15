#!/usr/bin/env bash
# Read-only V31 email-uniqueness upgrade precheck.
#
# Usage:
#   DATABASE_URL='postgres://...' bash scripts/dev/precheck_email_uniqueness.sh
#   DATABASE_URL='root:root@tcp(127.0.0.1:3306)/db?...' DB_DRIVER=mysql \
#     bash scripts/dev/precheck_email_uniqueness.sh
#
# This script never updates, merges or deletes data. Run it against an
# authorized backup/isolated copy before attempting V31. PostgreSQL duplicate
# keys intentionally use lower(email), matching the generated unique index;
# they do not trim the local part because the index also does not trim.
# MySQL has no V31 incremental chain; the same queries audit its current-state
# baseline for equivalent active-profile duplicates. Its unique index covers
# email(255), so the MySQL query groups the normalized 255-char prefix rather
# than the complete address.
set -euo pipefail

if [[ -z "${DATABASE_URL:-}" ]]; then
  echo "DATABASE_URL is required and must point to an authorized backup or isolated database" >&2
  exit 2
fi

driver="${DB_DRIVER:-}"
if [[ -z "$driver" ]]; then
  case "$DATABASE_URL" in
    postgres://*|postgresql://*) driver="pgx" ;;
    *) driver="mysql" ;;
  esac
fi

case "$driver" in
  pg|pgx|postgres|postgresql)
    command -v psql >/dev/null 2>&1 || { echo "psql is required" >&2; exit 2; }
    psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -P pager=off <<'SQL'
BEGIN;
SET TRANSACTION READ ONLY;
SET LOCAL search_path TO guliangiam;

\echo '== Orphan profiles: V31 cannot backfill organization_id =='
SELECT p.user_id, p.email, p.deleted_at
FROM guliangiam.user_profiles p
LEFT JOIN guliangiam.users u ON u.id = p.user_id
WHERE u.id IS NULL
ORDER BY p.user_id;

\echo '== Active-profile duplicate keys that will fail uq_user_profiles_email_active =='
SELECT u.organization_id,
       lower(p.email) AS email_key,
       count(*) AS profile_rows,
       count(*) FILTER (WHERE p.email_verified) AS verified_rows
FROM guliangiam.user_profiles p
JOIN guliangiam.users u ON u.id = p.user_id
WHERE p.deleted_at IS NULL
  AND p.email IS NOT NULL
GROUP BY u.organization_id, lower(p.email)
HAVING count(*) > 1
ORDER BY u.organization_id, email_key;

\echo '== Duplicate rows detail (needed for account-level disposition) =='
SELECT u.organization_id, lower(p.email) AS email_key,
       p.user_id, u.username, u.status, u.deleted_at AS user_deleted_at,
       p.email AS stored_email, p.email_verified, p.deleted_at AS profile_deleted_at
FROM guliangiam.user_profiles p
JOIN guliangiam.users u ON u.id = p.user_id
JOIN (
  SELECT u2.organization_id, lower(p2.email) AS email_key
  FROM guliangiam.user_profiles p2
  JOIN guliangiam.users u2 ON u2.id = p2.user_id
  WHERE p2.deleted_at IS NULL AND p2.email IS NOT NULL
  GROUP BY u2.organization_id, lower(p2.email)
  HAVING count(*) > 1
) d ON d.organization_id = u.organization_id
   AND d.email_key = lower(p.email)
WHERE p.deleted_at IS NULL AND p.email IS NOT NULL
ORDER BY u.organization_id, email_key, p.user_id;

ROLLBACK;
SQL
    ;;
  mysql)
    command -v mysql >/dev/null 2>&1 || { echo "mysql client is required for DB_DRIVER=mysql" >&2; exit 2; }
    # Accept the Go DSN form used by the verification scripts:
    # user:password@tcp(host:port)/database?...
    dsn="$DATABASE_URL"
    if [[ "$dsn" != *"@tcp("*")/"* ]]; then
      echo "MySQL DATABASE_URL must use user:password@tcp(host:port)/database format" >&2
      exit 2
    fi
    creds="${dsn%%@tcp(*}"
    rest="${dsn#*@tcp(}"
    hostport="${rest%%)*}"
    dbpart="${rest#*/}"
    dbname="${dbpart%%\?*}"
    user="${creds%%:*}"
    pass="${creds#*:}"
    host="${hostport%%:*}"
    port="${hostport##*:}"
    export MYSQL_PWD="$pass"
    mysql --protocol=TCP --host="$host" --port="$port" --user="$user" "$dbname" \
      --batch --raw --show-warnings <<'SQL'
START TRANSACTION READ ONLY;

SELECT 'orphan_profiles' AS section;
SELECT p.user_id, p.email, p.deleted_at
FROM user_profiles p
LEFT JOIN users u ON u.id = p.user_id
WHERE u.id IS NULL
ORDER BY p.user_id;

SELECT 'duplicate_email_keys' AS section;
SELECT u.organization_id, left(lower(p.email), 255) AS email_key,
       count(*) AS profile_rows,
       sum(CASE WHEN p.email_verified THEN 1 ELSE 0 END) AS verified_rows
FROM user_profiles p
JOIN users u ON u.id = p.user_id
WHERE p.deleted_at IS NULL AND p.email IS NOT NULL
GROUP BY u.organization_id, left(lower(p.email), 255)
HAVING count(*) > 1
ORDER BY u.organization_id, email_key;

SELECT 'duplicate_rows_detail' AS section;
SELECT u.organization_id, left(lower(p.email), 255) AS email_key,
       p.user_id, u.username, u.status, u.deleted_at AS user_deleted_at,
       p.email AS stored_email, p.email_verified, p.deleted_at AS profile_deleted_at
FROM user_profiles p
JOIN users u ON u.id = p.user_id
JOIN (
  SELECT u2.organization_id, left(lower(p2.email), 255) AS email_key
  FROM user_profiles p2
  JOIN users u2 ON u2.id = p2.user_id
  WHERE p2.deleted_at IS NULL AND p2.email IS NOT NULL
  GROUP BY u2.organization_id, left(lower(p2.email), 255)
  HAVING count(*) > 1
) d ON d.organization_id = u.organization_id
   AND d.email_key = left(lower(p.email), 255)
WHERE p.deleted_at IS NULL AND p.email IS NOT NULL
ORDER BY u.organization_id, email_key, p.user_id;

ROLLBACK;
SQL
    ;;
  *)
    echo "unsupported DB_DRIVER=$driver (want pgx or mysql)" >&2
    exit 2
    ;;
esac
