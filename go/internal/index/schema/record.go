// Package schema defines the EMMA Unified Index record shapes used by the
// Search and Ingest APIs, as the Rails clients read and write them:
// MetadataRecord (app/records/search/record/metadata_record.rb),
// IngestionRecord (app/records/ingest/record/ingestion_record.rb, the
// MetadataCommonRecord fields) and IdentifierRecord
// (app/records/ingest/record/identifier_record.rb).
package schema

// Record is a metadata record as stored in and returned by the index
// (Search::Record::MetadataRecord). Field order and names follow the Rails
// schema; empty fields are omitted.
type Record struct {
	RecordID string `json:"emma_recordId,omitempty"`
	TitleID  string `json:"emma_titleId,omitempty"`

	// === Common Emma Fields ===

	Repository                   string   `json:"emma_repository,omitempty"`
	Collection                   []string `json:"emma_collection,omitempty"`
	RepositoryRecordID           string   `json:"emma_repositoryRecordId,omitempty"`
	RetrievalLink                string   `json:"emma_retrievalLink,omitempty"`
	WebPageLink                  string   `json:"emma_webPageLink,omitempty"`
	LastRemediationDate          string   `json:"emma_lastRemediationDate,omitempty"`
	SortDate                     string   `json:"emma_sortDate,omitempty"`
	RepositoryUpdateDate         string   `json:"emma_repositoryUpdateDate,omitempty"`
	RepositoryMetadataUpdateDate string   `json:"emma_repositoryMetadataUpdateDate,omitempty"`
	PublicationDate              string   `json:"emma_publicationDate,omitempty"`
	LastRemediationNote          string   `json:"emma_lastRemediationNote,omitempty"`
	Version                      string   `json:"emma_version,omitempty"`
	FormatVersion                string   `json:"emma_formatVersion,omitempty"`
	FormatFeature                []string `json:"emma_formatFeature,omitempty"`

	// === Dublin Core Fields ===

	Title         string   `json:"dc_title,omitempty"`
	Creator       []string `json:"dc_creator,omitempty"`
	Identifier    []string `json:"dc_identifier,omitempty"`
	Publisher     string   `json:"dc_publisher,omitempty"`
	Relation      []string `json:"dc_relation,omitempty"`
	Language      []string `json:"dc_language,omitempty"`
	Rights        string   `json:"dc_rights,omitempty"`
	Description   string   `json:"dc_description,omitempty"`
	Format        string   `json:"dc_format,omitempty"`
	Type          string   `json:"dc_type,omitempty"`
	Subject       []string `json:"dc_subject,omitempty"`
	DateAccepted  string   `json:"dcterms_dateAccepted,omitempty"`
	DateCopyright string   `json:"dcterms_dateCopyright,omitempty"`

	// === Schema.org Fields ===

	AccessibilityFeature []string `json:"s_accessibilityFeature,omitempty"`
	AccessibilityControl []string `json:"s_accessibilityControl,omitempty"`
	AccessibilityHazard  []string `json:"s_accessibilityHazard,omitempty"`
	AccessibilityAPI     []string `json:"s_accessibilityAPI,omitempty"`
	AccessibilitySummary string   `json:"s_accessibilitySummary,omitempty"`
	AccessMode           []string `json:"s_accessMode,omitempty"`
	AccessModeSufficient []string `json:"s_accessModeSufficient,omitempty"`

	// === Remediation Fields ===

	RemSource              string   `json:"rem_source,omitempty"`
	RemMetadataSource      []string `json:"rem_metadataSource,omitempty"`
	RemRemediatedBy        []string `json:"rem_remediatedBy,omitempty"`
	RemComplete            *bool    `json:"rem_complete,omitempty"`
	RemCoverage            string   `json:"rem_coverage,omitempty"`
	RemRemediatedAspects   []string `json:"rem_remediatedAspects,omitempty"`
	RemTextQuality         string   `json:"rem_textQuality,omitempty"`
	RemStatus              string   `json:"rem_status,omitempty"`
	RemRemediationDate     string   `json:"rem_remediationDate,omitempty"`
	RemComments            string   `json:"rem_comments,omitempty"`
	RemRemediationComments string   `json:"rem_remediationComments,omitempty"`

	// === Fields not yet supported by the EMMA Unified Index ===

	BibSeries         string `json:"bib_series,omitempty"`
	BibSeriesType     string `json:"bib_seriesType,omitempty"`
	BibSeriesPosition string `json:"bib_seriesPosition,omitempty"`
}

// Identifier uniquely identifies a record in the index
// (Ingest::Record::IdentifierRecord): either RecordID, or Repository,
// RepositoryRecordID, Format and optionally FormatVersion.
type Identifier struct {
	RecordID           string `json:"emma_recordId,omitempty"`
	Repository         string `json:"emma_repository,omitempty"`
	RepositoryRecordID string `json:"emma_repositoryRecordId,omitempty"`
	FormatVersion      string `json:"emma_formatVersion,omitempty"`
	Format             string `json:"dc_format,omitempty"`
}

// Key returns the unique identifier represented by the instance
// (IdentifierRecord#identifier): RecordID if given, otherwise
// "repo-rid-fmt[-version]". It is empty when nothing identifies a record.
func (id Identifier) Key() string {
	if id.RecordID != "" {
		return id.RecordID
	}
	if id.Repository == "" || id.RepositoryRecordID == "" || id.Format == "" {
		return ""
	}
	return RecordID(id.Repository, id.RepositoryRecordID, id.Format, id.FormatVersion)
}

// Exact reports whether the identifier names one record id (RecordID given,
// or a format version given). Otherwise it matches every format version of
// the repository/record/format triple.
func (id Identifier) Exact() bool {
	return id.RecordID != "" || id.FormatVersion != ""
}
