#!/usr/bin/env bash
# go/testdata/contract/record_slice6.sh
#
# Records the slice 6 (Manifests and bulk) GET responses of the Rails
# reference app for the Go parity tests:
#
#   go/testdata/golden/6/status_matrix.tsv          user, method, path, status, location
#   go/testdata/golden/6/<user>_<name>.<fmt>        JSON/XML bodies
#   go/testdata/golden/6/html/<user>_<name>.html    HTML pages (outline parity)
#
# Usage (from go/), with the Rails app in the test environment on :3999 and
# the test fixtures loaded (bin/rails test test/models/manifest_test.rb
# reloads them):
#
#   RAILS=http://127.0.0.1:3999 testdata/contract/record_slice6.sh
#
# Only GET requests that do not write to the database are recorded here.
# Manifest ids are the fixture UUIDs (FixtureSet.identify(label, :uuid)).

set -euo pipefail

RAILS="${RAILS:-http://127.0.0.1:3999}"
OUT="${OUT:-$(dirname "$0")/../golden/6}"
DB="${RAILS_DB:-emma_test}"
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

mid() { psql -d "$DB" -At -c "select id from manifests where name = '$1'"; }
iid() { psql -d "$DB" -At -c "select mi.id from manifest_items mi join manifests m on m.id = mi.manifest_id where m.name = '$1' order by mi.row, mi.id limit 1"; }

OWN=$(mid 'Manifest A by test_dso_1')    # test_dso_1 (org one)
ORG=$(mid 'Manifest A by test_man_1')    # same org, other user
OTHER=$(mid 'Manifest A by test_dso_2')  # other org
ITEM=$(iid 'Manifest A by test_dso_1')
ORG_ITEM=$(iid 'Manifest A by test_man_1')
JOB=00000000-0000-4000-8000-000000000001

: >"$OUT/status_matrix.tsv"

READ_PATHS=(
  /manifest /manifest/index /manifest/list_all /manifest/list_org /manifest/list_own
  /manifest/show_select /manifest/edit_select /manifest/delete_select /manifest/remit_select
  /manifest/show "/manifest/show/$OWN" "/manifest/show/$ORG" "/manifest/show/$OTHER"
  /manifest/new /manifest/edit "/manifest/edit/$OWN" "/manifest/edit/$OTHER"
  /manifest/delete "/manifest/delete/$OWN" "/manifest/delete/$OTHER"
  /manifest/remit "/manifest/remit/$OWN" "/manifest/remit/$OTHER"
  "/manifest/$OWN" "/manifest/get_job_result/$JOB" "/manifest/get_job_result/$JOB/data"
  "/manifest/list_own?page=2" "/manifest/show/00000000-0000-4000-8000-00000000abcd"
  "/manifest_item/$OWN" "/manifest_item/$OTHER" "/manifest_item/$OWN/$ITEM" "/manifest_item/show/$OWN/$ITEM"
  "/manifest_item/$ORG/$ORG_ITEM" "/manifest_item/new/$OWN"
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
  for name in list_all list_org list_own; do
    for f in json xml; do body "$user" "/manifest/$name.$f" "${user}_$name.$f"; done
  done
  for f in json xml; do
    body "$user" "/manifest/show/$OWN.$f" "${user}_show.$f"
    body "$user" "/manifest_item/$OWN.$f" "${user}_items.$f"
    body "$user" "/manifest_item/$OWN/$ITEM.$f" "${user}_item.$f"
  done
  for name in list_all list_org list_own show_select edit_select delete_select remit_select new; do
    body "$user" "/manifest/$name" "html/${user}_$name.html"
  done
  body "$user" "/manifest/show/$OWN" "html/${user}_show.html"
  body "$user" "/manifest/edit/$OWN" "html/${user}_edit.html"
  body "$user" "/manifest/remit/$OWN" "html/${user}_remit.html"
  body "$user" "/manifest/delete/$OWN" "html/${user}_delete.html"
  body "$user" "/manifest_item/$OWN" "html/${user}_items.html"
  body "$user" "/manifest_item/$OWN/$ITEM" "html/${user}_item.html"
done
echo "recorded $(wc -l <"$OUT/status_matrix.tsv") status rows into $OUT"
