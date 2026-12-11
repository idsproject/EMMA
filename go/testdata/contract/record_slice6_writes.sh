#!/usr/bin/env bash
# go/testdata/contract/record_slice6_writes.sh
#
# Records the slice 6 manifest write requests of the Rails reference app as
# a test_dso_1 session, the way manifest-edit.js / manifest-remit.js send
# them (jQuery XHR: X-Requested-With, Accept JSON, form-encoded bodies;
# the bulk endpoints with the header "Content-Type: multipart/form-data"
# that the JS sets without a boundary):
#
#   go/testdata/golden/6/writes.tsv           step, method, path, status, location, X-Flash-Message
#   go/testdata/golden/6/write_<step>.body    response bodies
#
# The manifests tables of the test database are changed; reload the
# fixtures afterwards (bin/rails test test/models/manifest_test.rb).
#
# Usage (from go/): RAILS=http://127.0.0.1:3999 testdata/contract/record_slice6_writes.sh

set -euo pipefail
RAILS="${RAILS:-http://127.0.0.1:3999}"
DB="${RAILS_DB:-emma_test}"
OUT="${OUT:-$(dirname "$0")/../golden/6}"
FILES="$(dirname "$0")/../../../test/fixtures/files"
JAR=$(mktemp)
HDR=$(mktemp)
trap 'rm -f "$JAR" "$HDR"' EXIT
: >"$OUT/writes.tsv"

curl -s -o /dev/null -c "$JAR" -b "$JAR" "$RAILS/users/sign_in_as?id=test_dso_1@one_university.edu"

XHR=(-H 'X-Requested-With: XMLHttpRequest' -H 'Accept: application/json, text/javascript, */*; q=0.01')

step() { # name method path [curl args...]
  local name=$1 method=$2 path=$3
  shift 3
  local res
  res=$(curl -s -o "$OUT/write_$name.body" -D "$HDR" -c "$JAR" -b "$JAR" -X "$method" -w '%{http_code}\t%{redirect_url}' "$@" "$RAILS$path")
  local code=${res%%$'\t'*} loc=${res#*$'\t'}
  loc=${loc#"$RAILS"}
  local fl
  fl=$(grep -i '^X-Flash-Message:' "$HDR" | cut -d' ' -f2- | tr -d '\r' || true)
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$name" "$method" "$path" "$code" "$loc" "$fl" >>"$OUT/writes.tsv"
  sleep 0.2
}

json() { python3 -c "import json,sys; print(json.load(open(sys.argv[1]))$2)" "$OUT/write_$1.body"; }

# --- manifest (XHR, as manifest-edit.js)
step create POST /manifest/create "${XHR[@]}" --data-urlencode "name=Recorded manifest"
M=$(json create "['id']")
step update PUT "/manifest/update/$M" "${XHR[@]}" --data-urlencode "name=Recorded manifest renamed"
step update_post POST "/manifest/update/$M" "${XHR[@]}" --data-urlencode "name=x"

# --- items
step item_create POST "/manifest_item/create/$M" "${XHR[@]}" \
  --data-urlencode "manifest_item[row]=1" --data-urlencode "manifest_item[delta]=0" --data-urlencode "manifest_item[dc_title]=Row One"
I=$(python3 -c "import json,sys; d=json.load(open(sys.argv[1])); d=d.get('response',d); print(d['id'])" "$OUT/write_item_create.body")
step start_edit POST "/manifest_item/start_edit/$I" "${XHR[@]}" --data-urlencode "row=1" --data-urlencode "delta=0"
step finish_edit POST "/manifest_item/finish_edit/$I" "${XHR[@]}" \
  --data-urlencode "manifest_item[row]=1" --data-urlencode "manifest_item[delta]=0" --data-urlencode "manifest_item[dc_creator]=Author One"
step finish_edit_bad POST "/manifest_item/finish_edit/$I" "${XHR[@]}" \
  --data-urlencode "manifest_item[row]=1" --data-urlencode "manifest_item[delta]=0" --data-urlencode "manifest_item[emma_publicationDate]=not a date"
step row_update POST "/manifest_item/row_update/$I" "${XHR[@]}" \
  --data-urlencode "manifest_item[row]=1" --data-urlencode "manifest_item[delta]=0" --data-urlencode "manifest_item[dc_language]=eng" \
  --data-urlencode "manifest_item[dc_identifier]=isbn:9780306406157"

# --- bulk import as the JS sends it (form body, multipart Content-Type without boundary)
CSV=$(cat "$FILES/import.csv")
step bulk_create_js POST "/manifest_item/bulk/create/$M" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: text/html' \
  -H 'Content-Type: multipart/form-data' --data-urlencode "data=$CSV" --data-urlencode "type=csv" \
  --data-urlencode "row=1" --data-urlencode "delta=0"
# --- bulk import with a real multipart body
step bulk_create_mp POST "/manifest_item/bulk/create/$M" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: text/html' \
  -F "data=<$FILES/import.csv" -F "type=csv" -F "row=1" -F "delta=1"
step bulk_update_post POST "/manifest_item/bulk/update/$M" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: text/html' \
  -F "data=<$FILES/import.json" -F "type=json" -F "row=2" -F "delta=0"
step bulk_update_put PUT "/manifest_item/bulk/update/$M" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: text/html' \
  -F "data=<$FILES/import.json" -F "type=json" -F "row=2" -F "delta=0"
IDS=$(psql -d "$DB" -At -c "select id from manifest_items where manifest_id = '$M' order by id")
I2=$(echo "$IDS" | sed -n 2p)
I3=$(echo "$IDS" | sed -n 3p)
step bulk_fields PUT "/manifest_item/bulk/fields/$M" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: text/html' \
  -F "data[$I2][file_data][name]=file_b.txt" -F "data[$I2][file_data][size]=7"
step bulk_destroy DELETE "/manifest_item/bulk/destroy/$M" "${XHR[@]}" -F "ids[]=$I3"
step upload POST "/manifest_item/upload" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: */*' \
  -F "id=$I" -F "file=@$FILES/file_a.txt;type=text/plain"
step upload_fd_only POST "/manifest_item/upload" -H 'X-Requested-With: XMLHttpRequest' -H 'Accept: */*' \
  -H 'X-Update-FileData-Only: true' -F "id=$I2" -F "file=@$FILES/file_b.txt;type=text/plain"
step save POST "/manifest/save/$M" "${XHR[@]}"
psql -d "$DB" -At -F $'\t' -c "select id, row, delta, coalesce(file_status,''), coalesce(data_status,''), coalesce(ready_status,''), coalesce(dc_title,''), coalesce(field_error::text,'') from manifest_items where manifest_id = '$M' order by row, delta, id" >"$OUT/rows_save.tsv"
step start_edit2 POST "/manifest_item/start_edit/$I" "${XHR[@]}" --data-urlencode "row=1" --data-urlencode "delta=0"
step finish_edit2 POST "/manifest_item/finish_edit/$I" "${XHR[@]}" \
  --data-urlencode "manifest_item[row]=1" --data-urlencode "manifest_item[delta]=0" --data-urlencode "manifest_item[dc_title]=Changed"
step cancel POST "/manifest/cancel/$M" "${XHR[@]}"
psql -d "$DB" -At -F $'\t' -c "select id, row, delta, coalesce(dc_title,''), coalesce(backup::text,'') from manifest_items where manifest_id = '$M' order by row, delta, id" >"$OUT/rows_cancel.tsv"
step job_result GET "/manifest/get_job_result/00000000-0000-4000-8000-000000000001" "${XHR[@]}"
step job_result_col GET "/manifest/get_job_result/00000000-0000-4000-8000-000000000001?column=error" "${XHR[@]}"

# --- HTML form requests
step create_html POST /manifest/create -H 'Accept: text/html' --data-urlencode "name=Form manifest"
M2=$(psql -d "$DB" -At -c "select id from manifests where name = 'Form manifest'")
step update_html PUT "/manifest/update/$M2" -H 'Accept: text/html' --data-urlencode "name=Form manifest 2"
step destroy_item_html DELETE "/manifest_item/destroy/$M/$I" -H 'Accept: text/html'
step destroy_html DELETE "/manifest/destroy/$M2" -H 'Accept: text/html'
step destroy_other DELETE "/manifest/destroy/$(psql -d "$DB" -At -c "select id from manifests where name = 'Manifest A by test_dso_2'")" -H 'Accept: text/html'
step destroy_xhr DELETE "/manifest/destroy/$M" "${XHR[@]}"
echo "recorded $(wc -l <"$OUT/writes.tsv") steps"
