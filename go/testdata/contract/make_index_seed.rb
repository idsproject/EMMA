# go/testdata/contract/make_index_seed.rb
#
# Generates go/testdata/golden/4/index_seed.json: a deterministic set of
# synthetic EMMA Unified Index records (PUT /records payloads) for the slice 4
# (Search) parity recordings. The Rails reference app and the Go service are
# recorded against an emma-index loaded with exactly these records
# (testdata/contract/seed_index.sh).
#
# Usage (from go/): ruby testdata/contract/make_index_seed.rb > testdata/golden/4/index_seed.json
#
# Coverage:
# - more than 300 file-level records whose titles contain "man" (three pages
#   of 100 records for test/system/search_test.rb list tests);
# - several formats per edition, several editions per work (title grouping);
# - multi-volume works (emma_version / bib_seriesPosition) for title parts;
# - BiblioVault records carry emma_retrievalLink (S3 transfer object) and
#   EMMA records the Upload.make_retrieval_link URL;
# - repositories emma, internetArchive, ace, biblioVault, openAlex (partner
#   flag tests); every record also matches the title search "the".

require 'json'

RNG = Random.new(20261208)

def pick(list)
  list[RNG.rand(list.size)]
end

def isbn13(seq)
  base = format('978%09d', 100_000_000 + seq * 7919 % 899_999_999)
  sum  = base.chars.each_with_index.sum { |c, i| c.to_i * (i.even? ? 1 : 3) }
  base + ((10 - sum % 10) % 10).to_s
end

def date(year, seq)
  format('%04d-%02d-%02d', year, (seq % 12) + 1, (seq % 28) + 1)
end

SUBJECTS = [
  'Short stories', 'Fantasy fiction', 'Science fiction', 'American fiction',
  'Mathematics', 'History', 'Biography', 'Poetry', 'Philosophy', 'Physics'
].freeze

CREATORS = [
  'Ellison, Ralph', 'Hemingway, Ernest', 'Wells, H. G.', 'Twain, Mark',
  'Austen, Jane', 'Morrison, Toni', 'Baldwin, James', 'Le Guin, Ursula K.',
  'Orwell, George', 'Woolf, Virginia', 'Shelley, Mary', 'Dickens, Charles'
].freeze

PUBLISHERS = [
  'Penguin Books', 'Vintage', 'Oxford University Press', 'Random House',
  'University of Michigan Press', 'Scholastic'
].freeze

HEADS = [
  'The Invisible Man', 'The Old Man and the Sea', 'The Man Who Fell',
  'The Man in the High Castle', 'The Iron Man', 'The Last Man',
  'The Man Without Qualities', 'The Wise Man', 'The Third Man',
  'The Man of Property', 'The Tin Man', 'The Quiet Man', 'The Gentle Man',
  'The Man from the North', 'The Common Man', 'The Man of Science',
  'The Lonely Man', 'The Free Man', 'The Unknown Man', 'The Man at the Gate'
].freeze

TAILS = [
  '', ': a novel', ': stories', ': a study', ': selected essays',
  ': a play'
].freeze

FORMATS = {
  'emma'            => %w[epub pdf daisy brf word],
  'internetArchive' => %w[pdf epub daisy],
  'ace'             => %w[pdf epub],
  'biblioVault'     => %w[epub pdf],
  'openAlex'        => %w[pdf]
}.freeze

FEATURES = {
  'epub'  => [%w[], %w[tts]],
  'pdf'   => [%w[imagePdf], %w[digitalTextPdf]],
  'daisy' => [%w[human], %w[tts]],
  'brf'   => [%w[grade2], %w[ueb grade2]],
  'word'  => [%w[]]
}.freeze

A11Y = [
  %w[alternativeText tableOfContents], %w[structuralNavigation],
  %w[readingOrder printPageNumbers], %w[]
].freeze

REPOS = (%w[emma] * 6 + %w[internetArchive internetArchive ace biblioVault openAlex]).freeze

records = []
seq     = 0

HEADS.each_with_index do |head, h|
  TAILS.each_with_index do |tail, t|
    next if (h + t).odd? && t > 3
    work     = h * TAILS.size + t
    title    = "#{head}#{tail}"
    repo     = REPOS[work % REPOS.size]
    creator  = CREATORS[work % CREATORS.size]
    volumes  = (work % 9).zero? ? 2 : 1
    editions = (work % 4).zero? ? 2 : 1
    editions.times do |e|
      isbn = isbn13(work * 10 + e)
      volumes.times do |v|
        rid =
          case repo
            when 'emma'            then format('u%06x', 0xa00000 + work * 16 + e * 4 + v)
            when 'internetArchive' then format('manwork%04d%02d', work, e * 4 + v)
            when 'ace'             then format('acework%04d%02d', work, e * 4 + v)
            when 'biblioVault'     then format('bv%07d', work * 10 + e * 4 + v)
            else                        format('W%09d', 300_000_000 + work * 10 + e * 4 + v)
          end
        fmts = FORMATS[repo].take(1 + (work + e) % FORMATS[repo].size)
        fmts.each_with_index do |fmt, f|
          seq += 1
          rec = {
            emma_repository:         repo,
            emma_repositoryRecordId: rid,
            dc_title:                (volumes > 1 ? "#{title}, Volume #{v + 1}" : title),
            dc_creator:              [creator, *(work.even? ? [] : [CREATORS[(work + 5) % CREATORS.size]])],
            dc_identifier:           ["isbn:#{isbn}", *(work % 3).zero? ? ["oclc:#{100_000 + work * 13 + e}"] : []],
            dc_publisher:            PUBLISHERS[(work + e) % PUBLISHERS.size],
            dc_language:             ['eng'],
            dc_rights:               (work % 5).zero? ? 'publicDomain' : 'copyright',
            dc_description:          "Synthetic record #{seq} for the EMMA search parity recordings.",
            dc_format:               fmt,
            dc_type:                 'text',
            dc_subject:              [SUBJECTS[work % SUBJECTS.size], SUBJECTS[(work + 3) % SUBJECTS.size]],
            dcterms_dateCopyright:   (1950 + work % 70).to_s,
            emma_publicationDate:    date(1950 + work % 70, work + e),
            emma_formatFeature:      FEATURES[fmt][(work + f) % FEATURES[fmt].size],
            s_accessibilityFeature:  A11Y[(work + f) % A11Y.size],
            s_accessibilitySummary:  (f.zero? ? 'Text is fully accessible.' : nil),
            rem_status:              (repo == 'emma' ? 'remediated' : 'bornAccessible'),
            rem_complete:            (repo == 'emma' ? f.even? : nil),
            rem_coverage:            (repo == 'emma' && f.odd? ? 'Chapters 1-4' : nil),
            rem_remediationDate:     (repo == 'emma' ? date(2020 + seq % 5, seq) : nil),
            emma_lastRemediationDate: (repo == 'emma' ? date(2020 + seq % 5, seq) : nil),
            emma_repositoryUpdateDate: date(2021 + seq % 4, seq + 3),
            emma_version:            (volumes > 1 ? "Volume #{v + 1}" : nil),
            bib_seriesPosition:      (volumes > 1 ? (v + 1).to_s : nil),
            emma_formatVersion:      (fmt == 'epub' ? '3.0' : nil),
            emma_collection:         (repo == 'biblioVault' ? ['bibliovault_ump'] : nil),
            # BiblioVault items name their S3 transfer object (the Rails
            # collection template has no %{id}/%{fmt} download URL).
            emma_retrievalLink:
              case repo
                when 'biblioVault' then "https://bibliovault-transfer.s3.amazonaws.com/emma/#{rid}.#{fmt}"
                when 'emma'        then "https://emma.lib.virginia.edu/download/#{rid}"
              end
          }
          records << rec.compact.reject { |_, val| val.respond_to?(:empty?) && val.empty? }
        end
      end
    end
  end
end

puts JSON.pretty_generate(records)
