# go/testdata/contract/index_contract.rb
#
# Index contract check (transformation-definition section 8): drives the
# UNMODIFIED Rails IngestService and SearchService against a running
# emma-index and records every request and response.
#
# Usage (from the repository root, emma-index listening on :8082 with
# INGEST_API_KEY=contract-key on an empty index):
#
#   SERVICE_SEARCH_STAGING=http://localhost:8082 \
#   SERVICE_SEARCH_PRODUCTION=http://localhost:8082 \
#   SERVICE_INGEST_STAGING=http://localhost:8082 \
#   SERVICE_INGEST_PRODUCTION=http://localhost:8082 \
#   INGEST_API_KEY=contract-key DEPLOYMENT=local RAILS_ENV=development \
#   DBHOST=... DBNAME=emma_development DBUSER=... DBPASSWD=... \
#   bin/rails runner go/testdata/contract/index_contract.rb go/testdata/golden/1a/index_contract.json
#
# Records are unsaved Upload instances built from the test/fixtures/uploads.yml
# "emma_with_data" metadata, so the Rails Upload -> IngestionRecord path is
# exercised. The script exits non-zero when any check fails.

require 'json'

out_path = ARGV.first or abort('usage: index_contract.rb OUTPUT.json')

TITLE_PREFIX = UploadWorkflow::Properties::UPLOAD_DEV_TITLE_PREFIX
UPDATED_AT   = Time.utc(2024, 5, 6, 7, 8, 9)

# The test/fixtures/uploads.yml "emma_with_data" metadata.
FIXTURE_DATA = {
  dc_creator:      ['Edgar Allan Poe'],
  dc_format:       'epub',
  dc_language:     ['arm'],
  dc_rights:       'creativeCommons',
  dc_subject: [
    'Short stories',
    'Fantasy fiction',
    'Horror tales, American',
    'American fiction -- 19th century'
  ],
  dc_title:        "#{TITLE_PREFIX} - The Works of Edgar Allan Poe — Volume 2",
  dc_type:         'movingImage',
  emma_repository: 'emma',
  rem_comments:    'FAKE - do not use',
  rem_complete:    true,
  rem_status:      'bornAccessible'
}.freeze

def upload(sid, fmt, **data)
  meta = FIXTURE_DATA.merge(data)
  meta[:dc_format] = FileFormat.metadata_fmt(fmt) || meta[:dc_format]
  Upload.new(
    repository:    'emma',
    submission_id: sid,
    fmt:           fmt,
    emma_data:     meta.to_json,
    updated_at:    UPDATED_AT,
    created_at:    UPDATED_AT
  )
end

$log      = []
$failures = []

def exchange(name, svc, result)
  resp = svc.response
  env  = resp&.env
  url  = env&.url
  entry = {
    name:    name,
    request: env && {
      method:       env.method.to_s.upcase,
      path:         url.path,
      query:        url.query,
      content_type: env.request_headers['Content-Type'],
      api_key:      env.request_headers.key?('X-API-Key'),
      body:         env.request_body,
    },
    response: resp && { status: resp.status, body: resp.body.to_s },
    exception: svc.exception&.message,
  }
  $log << entry
  result
end

def check(name, ok, detail = nil)
  status = ok ? 'PASS' : 'FAIL'
  puts "#{status} #{name}#{" -- #{detail}" if detail && !ok}"
  $failures << name unless ok
end

ingest = IngestService.new
search = SearchService.new

poe1  = upload('u1a2b3c4d', 'epub')
poe2  = upload('u1a2b3c4d', 'pdf', dc_identifier: ['isbn:9780306406157'])
works = upload('u5e6f7a8b', 'daisy',
  dc_title:      "#{TITLE_PREFIX} - Tales of the Grotesque and Arabesque",
  dc_identifier: ['oclc:00012345'],
  dc_publisher:  'Lea and Blanchard',
  rem_status:    'remediated'
)

# === Submit (PUT /records) ===
resp = exchange('put_records', ingest, ingest.put_records(poe1, poe2, works))
check('put_records accepted', ingest.exception.nil? && resp.messages.blank?, resp.messages.inspect)

# === Retrieve (POST /recordGets) ===
list = exchange('get_records', ingest, ingest.get_records(poe1, works))
ids  = list.records.map(&:emma_recordId)
check('get_records returns submitted', ids == %w[emma-u1a2b3c4d-epub emma-u5e6f7a8b-daisy], ids.inspect)
check('get_records title', list.records.first&.dc_title == FIXTURE_DATA[:dc_title])

# === Search (GET /search) ===
res = exchange('search_keyword', search, search.get_records(q: 'Poe'))
check('search q', res.records.map(&:emma_recordId).sort == %w[emma-u1a2b3c4d-epub emma-u1a2b3c4d-pdf emma-u5e6f7a8b-daisy],
      res.records.map(&:emma_recordId).inspect)

res = exchange('search_title_format', search, search.get_records(title: 'grotesque', fmt: %w[daisy epub]))
check('search title+format', res.records.map(&:emma_recordId) == %w[emma-u5e6f7a8b-daisy], res.records.map(&:emma_recordId).inspect)

res = exchange('search_identifier', search, search.get_records(q: 'isbn:9780306406157'))
check('search identifier (moved from q)', res.records.map(&:emma_recordId) == %w[emma-u1a2b3c4d-pdf], res.records.map(&:emma_recordId).inspect)

res = exchange('search_oclc', search, search.get_records(identifier: 'oclc:00012345'))
check('search oclc leading zeros', res.records.map(&:emma_recordId) == %w[emma-u5e6f7a8b-daisy], res.records.map(&:emma_recordId).inspect)

res = exchange('search_publisher_only', search, search.get_records(publisher: 'Blanchard'))
check('search publisher-only (Rails adds formats)', res.records.map(&:emma_recordId) == %w[emma-u5e6f7a8b-daisy], res.records.map(&:emma_recordId).inspect)

res = exchange('search_sorted_page1', search, search.get_records(q: 'Poe', sort: 'title', limit: 2))
page1 = res.records.map(&:emma_recordId)
check('search sort title page 1', page1 == %w[emma-u5e6f7a8b-daisy emma-u1a2b3c4d-epub], page1.inspect)
last = res.records.last
res = exchange('search_sorted_page2', search,
  search.get_records(q: 'Poe', sort: 'title', limit: 2, prev_id: CGI.escape(last.emma_recordId), prev_value: CGI.escape(last.dc_title)))
check('search sort title page 2 (searchAfter)', res.records.map(&:emma_recordId) == %w[emma-u1a2b3c4d-pdf], res.records.map(&:emma_recordId).inspect)

res = exchange('search_filters', search,
  search.get_records(q: 'Poe', repository: 'emma', lastRemediationDate: '2024-05-01', sort: 'sortDate'))
check('search filters + date sort', res.records.size == 3, res.records.map(&:emma_recordId).inspect)

res = exchange('search_group', search, search.get_records(q: 'Poe', group: 'emma_repositoryRecordId'))
check('search group', res.records.map(&:emma_repositoryRecordId) == %w[u1a2b3c4d u1a2b3c4d u5e6f7a8b] ||
                      res.records.map(&:emma_repositoryRecordId) == %w[u5e6f7a8b u1a2b3c4d u1a2b3c4d],
      res.records.map(&:emma_repositoryRecordId).inspect)

begin
  exchange('search_bad_param', search, search.get_records(q: 'Poe', sort: 'title', size: 5000))
rescue SearchService::RequestError => e
  exchange('search_bad_param', search, nil)
  $log.last[:exception] = e.message
end
check('search bad param -> 400', $log.last.dig(:response, :status) == 400, $log.last.inspect)

# === Update (PUT /records) ===
works.set_emma_data(works.emma_metadata.merge(dc_title: "#{TITLE_PREFIX} - Tales (revised)"))
resp = exchange('put_records_update', ingest, ingest.put_records(works))
check('update accepted', ingest.exception.nil? && resp.messages.blank?, resp.messages.inspect)
list = exchange('get_records_updated', ingest, ingest.get_records(works))
check('update visible', list.records.first&.dc_title == "#{TITLE_PREFIX} - Tales (revised)", list.records.first&.dc_title.inspect)

# === Rejected submission (207) ===
# IngestService raises IngestService::ResponseError for 207 replies; the
# message is built by IngestService::Error#parse_create_errors.
bad = Ingest::Record::IngestionRecord.new(emma_repository: 'emma', emma_repositoryRecordId: 'ubadbad01', dc_format: 'epub')
begin
  exchange('put_records_partial', ingest, ingest.put_records(poe1, bad))
  check('partial failure raises', false, 'no exception')
rescue IngestService::ResponseError => e
  exchange('put_records_partial', ingest, nil)
  $log.last[:exception] = e.message
  check('partial failure parsed by Rails', e.message.include?('2 - missing field: dc_title'), e.message)
end

# === Delete (POST /recordDeletes) ===
resp = exchange('delete_records', ingest, ingest.delete_records(poe1))
check('delete accepted', ingest.exception.nil? && resp.messages.blank?, resp.messages.inspect)

# Repository-ID-only deletion expands to every format; emma-index treats
# formats that were never indexed as already deleted.
resp = exchange('delete_records_all_formats', ingest, ingest.delete_records('u1a2b3c4d'))
check('delete by repository id', ingest.exception.nil? && resp.messages.blank?, resp.messages.inspect)

list = exchange('get_records_after_delete', ingest, ingest.get_records(poe1, poe2, works))
check('deleted records gone', list.records.map(&:emma_recordId) == %w[emma-u5e6f7a8b-daisy], list.records.map(&:emma_recordId).inspect)

resp = exchange('delete_records_last', ingest, ingest.delete_records(works))
check('delete last', ingest.exception.nil? && resp.messages.blank?, resp.messages.inspect)
res = exchange('search_empty', search, search.get_records(q: 'Poe'))
check('index empty', res.records.empty?, res.records.map(&:emma_recordId).inspect)

File.write(out_path, JSON.pretty_generate($log) + "\n")
puts "#{$log.size} exchanges written to #{out_path}"
if $failures.present?
  puts "FAILED: #{$failures.join(', ')}"
  exit 1
end
puts 'ALL CHECKS PASSED'
