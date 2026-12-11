-- ManifestItem (app/models/manifest_item.rb).

-- name: GetManifestItem :one
SELECT * FROM manifest_items WHERE id = $1;

-- name: CreateManifestItem :one
INSERT INTO manifest_items (manifest_id, "row", delta, editing, deleting, last_saved, last_lookup, last_submit, created_at, updated_at, data_status, file_status, ready_status, file_data, repository, "emma_publicationDate", dc_title, emma_version, "bib_seriesType", bib_series, "bib_seriesPosition", dc_publisher, dc_creator, dc_identifier, dc_relation, dc_language, dc_rights, dc_description, dc_subject, dc_type, dc_format, "emma_formatFeature", "dcterms_dateAccepted", "dcterms_dateCopyright", rem_source, "rem_metadataSource", "rem_remediatedBy", rem_complete, rem_coverage, "rem_remediatedAspects", "rem_textQuality", rem_status, "rem_remediationDate", rem_comments, "s_accessibilityFeature", "s_accessibilityControl", "s_accessibilityHazard", "s_accessMode", "s_accessModeSufficient", "s_accessibilitySummary", backup, last_indexed, submission_id, field_error)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33, $34, $35, $36, $37, $38, $39, $40, $41, $42, $43, $44, $45, $46, $47, $48, $49, $50, $51, $52, $53, $54)
RETURNING *;

-- name: UpdateManifestItem :one
UPDATE manifest_items SET
    manifest_id = $2,
    "row" = $3,
    delta = $4,
    editing = $5,
    deleting = $6,
    last_saved = $7,
    last_lookup = $8,
    last_submit = $9,
    created_at = $10,
    updated_at = $11,
    data_status = $12,
    file_status = $13,
    ready_status = $14,
    file_data = $15,
    repository = $16,
    "emma_publicationDate" = $17,
    dc_title = $18,
    emma_version = $19,
    "bib_seriesType" = $20,
    bib_series = $21,
    "bib_seriesPosition" = $22,
    dc_publisher = $23,
    dc_creator = $24,
    dc_identifier = $25,
    dc_relation = $26,
    dc_language = $27,
    dc_rights = $28,
    dc_description = $29,
    dc_subject = $30,
    dc_type = $31,
    dc_format = $32,
    "emma_formatFeature" = $33,
    "dcterms_dateAccepted" = $34,
    "dcterms_dateCopyright" = $35,
    rem_source = $36,
    "rem_metadataSource" = $37,
    "rem_remediatedBy" = $38,
    rem_complete = $39,
    rem_coverage = $40,
    "rem_remediatedAspects" = $41,
    "rem_textQuality" = $42,
    rem_status = $43,
    "rem_remediationDate" = $44,
    rem_comments = $45,
    "s_accessibilityFeature" = $46,
    "s_accessibilityControl" = $47,
    "s_accessibilityHazard" = $48,
    "s_accessMode" = $49,
    "s_accessModeSufficient" = $50,
    "s_accessibilitySummary" = $51,
    backup = $52,
    last_indexed = $53,
    submission_id = $54,
    field_error = $55
WHERE id = $1
RETURNING *;

-- name: DeleteManifestItem :execrows
DELETE FROM manifest_items WHERE id = $1;

-- name: LastManifestItemRow :one
-- The row of the last item of a manifest (in_row_order).
SELECT coalesce((SELECT "row" FROM manifest_items WHERE manifest_id = $1
    ORDER BY "row" DESC NULLS LAST, delta DESC NULLS LAST, id DESC LIMIT 1), 0)::integer;
