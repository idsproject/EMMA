#!/usr/bin/env bash
# go/testdata/contract/record_slice5.sh
#
# Records the slice 5 (Uploads) responses of the Rails reference app for the
# Go parity tests:
#
#   go/testdata/golden/5/status_matrix.tsv   user, method, path, status, location
#   go/testdata/golden/5/<user>_<name>.<fmt> JSON/XML bodies
#   go/testdata/golden/5/html/<user>_<name>.html   HTML pages (outline parity)
#
# Usage (from go/), with the Rails app in the test environment on :3999
# (SHRINE_CLOUD_STORAGE=false, SERVICE_INGEST_TEST/SERVICE_SEARCH_TEST pointed
# at a local emma-index) and the test fixtures loaded:
#
#   RAILS=http://127.0.0.1:3999 testdata/contract/record_slice5.sh
#
# Only GET requests that do not change the database are recorded here
# (GET /upload/new, /upload/edit/:id and /upload/delete/:id start workflows
# that write to the uploads table; their status codes are recorded last,
# and the uploads table must be restored afterwards).

set -euo pipefail

RAILS="${RAILS:-http://127.0.0.1:3999}"
OUT="${OUT:-$(dirname "$0")/../golden/5}"
mkdir -p "$OUT/html"
JAR=$(mktemp -d)
trap 'rm -rf "$JAR"' EXIT

declare -A EMAIL=(
  [test_guest_1]=test_guest_1@one_university.edu
  [test_staff_1]=test_staff_1@one_university.edu
  [test_dso_1]=test_dso_1@one_university.edu
  [test_man_1]=test_man_1@one_university.edu
  [test_adm]=test_adm@virginia.edu
)
USERS=(anonymous test_guest_1 test_staff_1 test_dso_1 test_man_1 test_adm)

signin() {
  local user=$1 jar="$JAR/$1"
  rm -f "$jar"
  if [[ $user != anonymous ]]; then
    curl -s -o /dev/null -c "$jar" -b "$jar" "$RAILS/users/sign_in_as?id=${EMAIL[$user]}"
  else
    curl -s -o /dev/null -c "$jar" -b "$jar" "$RAILS/health/version"
  fi
}

# status USER METHOD PATH: one status-matrix row.
status() {
  local user=$1 method=$2 path=$3 jar="$JAR/$1"
  local res
  res=$(curl -s -o /dev/null -c "$jar" -b "$jar" -X "$method" -w '%{http_code}\t%{redirect_url}' "$RAILS$path")
  local code=${res%%$'\t'*} loc=${res#*$'\t'}
  loc=${loc#"$RAILS"}
  printf '%s\t%s\t%s\t%s\t%s\n' "$user" "$method" "$path" "$code" "$loc" >>"$OUT/status_matrix.tsv"
}

# body USER PATH FILE: save a response body.
body() {
  local user=$1 path=$2 file=$3 jar="$JAR/$1"
  curl -s -c "$jar" -b "$jar" "$RAILS$path" >"$OUT/$file"
}

: >"$OUT/status_matrix.tsv"

ID_EXAMPLE=$(psql -d "${RAILS_DB:-emma_test}" -At -c "select id from uploads where submission_id is not null and file_data is not null order by id limit 1")
READ_PATHS=(
  /upload /upload/index /upload/list_all /upload/list_org /upload/list_own
  /upload/show_select /upload/edit_select /upload/delete_select
  /upload/show "/upload/show/$ID_EXAMPLE" /upload/show/99999 "/upload/show/1-3"
  /upload/edit /upload/delete
  /upload/admin /upload/records "/upload/check/$ID_EXAMPLE"
  "/upload/list_all?group=done" "/upload/list_all?state=completed" "/upload/list_own?page=2"
  "/download/$ID_EXAMPLE"
)
for user in "${USERS[@]}"; do
  signin "$user"
  for p in "${READ_PATHS[@]}"; do
    for f in "" .json .xml; do
      case $p in
        *\?*) path="${p%%\?*}$f?${p#*\?}" ;;
        *) path="$p$f" ;;
      esac
      status "$user" GET "$path"
    done
  done
done

for user in "${USERS[@]}"; do
  signin "$user"
  for name in list_all list_org list_own records; do
    for f in json xml; do body "$user" "/upload/$name.$f" "${user}_$name.$f"; done
  done
  for f in json xml; do
    body "$user" "/upload/show/$ID_EXAMPLE.$f" "${user}_show.$f"
    body "$user" "/upload/admin.$f" "${user}_admin.$f"
  done
  for name in list_all list_own show_select edit_select delete_select admin; do
    body "$user" "/upload/$name" "html/${user}_$name.html"
  done
  body "$user" "/upload/show/$ID_EXAMPLE" "html/${user}_show.html"
done
echo "recorded $(wc -l <"$OUT/status_matrix.tsv") status rows into $OUT"
