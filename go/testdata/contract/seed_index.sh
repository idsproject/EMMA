#!/usr/bin/env bash
# go/testdata/contract/seed_index.sh
#
# Loads go/testdata/golden/4/index_seed.json into a running emma-index through
# the Ingest API (PUT /records with X-API-Key), as the slice 4 (Search) parity
# recordings require. The Rails reference app (SERVICE_SEARCH_* pointed at
# the same emma-index) and the Go service (EMMA_INDEX_URL) then search the
# same records.
#
# Usage (from go/):
#   INDEX_URL=http://localhost:8082 INGEST_API_KEY=seed-key testdata/contract/seed_index.sh
#
# Start emma-index on an empty scratch database first, e.g.
#   createdb emma_index_seed
#   DB_URL=postgres://.../emma_index_seed MIGRATIONS_DIR=index-migrations ./emma-index migrate
#   DEPLOYMENT=local INGEST_API_KEY=seed-key SERVERPORT=8082 DB_URL=... ./emma-index
#
# Records are sent in batches of 100. The script fails on any non-202 answer.

set -euo pipefail

INDEX_URL="${INDEX_URL:-http://localhost:8082}"
: "${INGEST_API_KEY:?INGEST_API_KEY must be set}"
SEED="${SEED:-$(dirname "$0")/../golden/4/index_seed.json}"
BATCH=100

slice() { python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); a=int(sys.argv[2]); print(len(d) if a<0 else json.dumps(d[a:a+int(sys.argv[3])]))' "$SEED" "$@"; }

total=$(slice -1 0)
for ((start = 0; start < total; start += BATCH)); do
  status=$(slice "$start" "$BATCH" |
    curl -sS -o /dev/stderr -w '%{http_code}' -X PUT \
      -H 'Content-Type: application/json' \
      -H "X-API-Key: ${INGEST_API_KEY}" \
      --data-binary @- "${INDEX_URL}/records")
  if [[ "$status" != 202 ]]; then
    echo "records $start..$((start + BATCH - 1)): HTTP $status" >&2
    exit 1
  fi
done
echo "loaded $total records into $INDEX_URL"
