# go/testdata/contract/pubid_record.rb
#
# Records PublicationIdentifier.create / #valid? / #to_s for a list of inputs
# (go/testdata/golden/4/pubid.json), replayed by internal/records/pubid tests.
#
# Usage (from the repository root):
#   RAILS_ENV=test DBNAME=emma_test ... bin/rails runner go/testdata/contract/pubid_record.rb go/testdata/golden/4/pubid.json

out_path = ARGV.first or abort('usage: pubid_record.rb OUTPUT.json')

INPUTS = [
  'isbn:9780756633905', '9780756633905', 'isbn:9780756633900', '978-0-7566-3390-5',
  'ISBN 0-8018-1149-X', '080181149X', '080181149x', 'isbn:080181149X', 'isbn:0801811490',
  'isbn:97807566339', '9780756633', 'lccn:2018012345', '2018012345', 'lccn:2018012',
  'lccn:67012671', '67012671', 'lccn:n  79021164', 'lccn:sh2001000147/xyz',
  'oclc:3012345678', '3012345678', 'oclc:301234567800', 'oclc:355867', '355867',
  'ocm12345678', 'ocn01234567', 'on1234567890', '(OCoLC)12345678', 'OCoLC:1234',
  'oclc:0012345678', 'doi:10.26717/bjstr.2024.55.008734', '10.26717/bjstr.2024.55.008734',
  'https://doi.org/10.1000/xyz123', 'doi:11.1000/xyz', '10.1/x', 'issn:0378-5955',
  'issn:0378-5954', '0378-5955', '03785955', 'issn:2434-561X', 'upc:036000291452',
  '036000291452', 'upc:036000291453', '03600029145', 'foo:bar', 'man', 'Title search term 1',
  'Standard identifier 1', '12', '123', '1234567', '12345678', '123456789', '1234567890123',
  '12345678901234', 'X', '', '   ', 'isbn:', 'isbn: 9780756633905 ', 'abc:9780756633905',
  'ab:2018012345', 'oclc:on1234567890', '9780756633905, 080181149X'
].freeze

def entry(v)
  id = PublicationIdentifier.create(v)
  {
    input:   v,
    type:    id&.type&.to_s,
    value:   id&.value,
    to_s:    id&.to_s,
    valid:   !!id&.valid?,
    cast:    PublicationIdentifier.cast(v)&.to_s,
  }
end

result = {
  entries: INPUTS.map { entry(_1) },
  object_map: PublicationIdentifier.object_map('isbn:9780756633905,lccn:2018012;xyz | 3012345678').map { |t, id| [t, id&.to_s] },
}
File.write(out_path, JSON.pretty_generate(result) + "\n")
