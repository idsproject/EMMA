#!/usr/bin/env bash
# go/testdata/contract/record_slice5_writes.sh
#
# Records the slice 5 single-entry write workflow of the Rails reference app
# (create, edit, remove, cancel) as a test_dso_1 session:
#
#   go/testdata/golden/5/writes.tsv   step, method, path, status, location, flash
#   go/testdata/golden/5/write_<step>.json   JSON bodies (Uppy endpoint)
#   go/testdata/golden/5/rows_<step>.tsv     uploads table after each step
#
# The uploads table of the test database is changed; restore it afterwards.
#
# Usage (from go/): RAILS=http://127.0.0.1:3999 testdata/contract/record_slice5_writes.sh

set -euo pipefail
RAILS="${RAILS:-http://127.0.0.1:3999}"
DB="${RAILS_DB:-emma_test}"
OUT="${OUT:-$(dirname "$0")/../golden/5}"
EPUB="$(dirname "$0")/../../../test/fixtures/files/pg2148.epub"
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT
: >"$OUT/writes.tsv"

curl -s -o /dev/null -c "$JAR" -b "$JAR" "$RAILS/users/sign_in_as?id=test_dso_1@one_university.edu"

flash() {
  curl -s -c "$JAR" -b "$JAR" "$RAILS${1:-/upload/list_own}" |
    python3 -c 'import re,sys,html; s=sys.stdin.read(); m=re.findall(r"<div class=\"flash (?:notice|alert)[^\"]*\"[^>]*>(.*?)</div>", s, re.S); print(" | ".join(" ".join(html.unescape(re.sub("<[^>]+>"," ",a)).split()) for a in m))'
}

step() { # name method path [curl args...]
  local name=$1 method=$2 path=$3
  shift 3
  local res
  res=$(curl -s -o "$OUT/write_$name.body" -c "$JAR" -b "$JAR" -X "$method" -H "Accept: ${ACCEPT:-text/html}" -w '%{http_code}\t%{redirect_url}' "$@" "$RAILS$path")
  local code=${res%%$'\t'*} loc=${res#*$'\t'}
  loc=${loc#"$RAILS"}
  local fl=""
  if [[ $code == 30* && -n $loc ]]; then fl=$(flash "${loc%%#*}"); fi
  sleep 0.3
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$name" "$method" "$path" "$code" "$loc" "$fl" >>"$OUT/writes.tsv"
  psql -d "$DB" -At -F $'\t' -c "select id, coalesce(state,''), coalesce(phase,''), coalesce(edit_state,''), coalesce(fmt,''), coalesce(ext,''), coalesce(emma_data,''), coalesce(edit_emma_data,'') from uploads order by id" >"$OUT/rows_$name.tsv"
}

# --- create
step new GET /upload/new
ID=$(grep -o 'action="/upload/create?id=[0-9]*' "$OUT/write_new.body" | grep -o '[0-9]*$')
SID=$(grep -o "id=\"value-SubmissionId-0\" value=\"[^\"]*" "$OUT/write_new.body" | sed "s/.*value=\"//")
ACCEPT="*/*" step upload POST "/upload/upload?id=$ID" -H 'X-Requested-With: XMLHttpRequest' -F "file=@$EPUB;type=application/epub+zip"
cp "$OUT/write_upload.body" "$OUT/write_upload.json"
step create POST "/upload/create?id=$ID" \
  --data-urlencode "redirect=/upload/list_own" --data-urlencode "upload[revert_data]=" \
  --data-urlencode "upload[file_data]=" --data-urlencode "commit=Upload" \
  --data-urlencode "id=$ID" --data-urlencode "submission_id=$SID" \
  --data-urlencode "dc_title=Test Title" --data-urlencode "dc_creator=Author One" \
  --data-urlencode "dc_type=movingImage" --data-urlencode "dc_format=rtf" \
  --data-urlencode "rem_complete=true" --data-urlencode "rem_status=bornAccessible" \
  --data-urlencode "dc_language[]=arm" --data-urlencode "dc_identifier=" \
  --data-urlencode "rem_comments=Comment here"

# --- edit
step edit GET "/upload/edit/$ID"
step update PUT "/upload/update/$ID" \
  --data-urlencode "redirect=/upload/edit_select" --data-urlencode "commit=Update" \
  --data-urlencode "id=$ID" --data-urlencode "dc_title=Changed Title" --data-urlencode "dc_creator=Author Two"

# --- cancel a new submission
step new2 GET /upload/new
ID2=$(grep -o 'action="/upload/create?id=[0-9]*' "$OUT/write_new2.body" | grep -o '[0-9]*$')
step cancel_post POST "/upload/cancel?id=$ID2"
step new3 GET /upload/new
ID3=$(grep -o 'action="/upload/create?id=[0-9]*' "$OUT/write_new3.body" | grep -o '[0-9]*$')
step cancel_get GET "/upload/cancel?id=$ID3&redirect=/upload/list_own"

# --- remove
step delete GET "/upload/delete/$ID"
step destroy DELETE "/upload/destroy/$ID" --data-urlencode "redirect=/upload/delete_select"
step destroy_missing DELETE "/upload/destroy/99999"
rm -f "$OUT"/write_*.body
echo "recorded $(wc -l <"$OUT/writes.tsv") steps"
