-- EMMA application tables, derived from db/schema.rb (version 2025_04_28_135014).
--
-- Table, column and index names are unchanged so that the Rails test fixtures
-- (test/fixtures/*.yml) load into this schema.  Tables listed as unused in the
-- transformation definition (section 2) are deliberately not created:
-- artifacts*, titles, editions*, periodicals, reading_lists*, members*,
-- roles, users_roles, entries, phases, actions, active_storage_*,
-- action_text_rich_texts, action_mailbox_inbound_emails.
--
-- The good_job_* tables are replaced by River's tables (later migrations) and
-- the sessions table uses the scs postgresstore schema (000002).
--
-- gen_random_uuid() is built into PostgreSQL 13+, so the "pgcrypto" extension
-- that db/schema.rb enables is not required.

CREATE TABLE IF NOT EXISTS downloads (
    id          bigserial PRIMARY KEY,
    user_id     bigint,
    source      character varying,
    record      character varying,
    fmt         character varying,
    publisher   character varying,
    link        character varying,
    created_at  timestamp(6) without time zone NOT NULL,
    updated_at  timestamp(6) without time zone NOT NULL
);
CREATE INDEX IF NOT EXISTS index_downloads_on_user_id ON downloads (user_id);

CREATE TABLE IF NOT EXISTS emma_statuses (
    id          bigserial PRIMARY KEY,
    item        character varying,
    value       character varying,
    active      boolean,
    created_at  timestamp(6) without time zone NOT NULL,
    updated_at  timestamp(6) without time zone NOT NULL
);

CREATE TABLE IF NOT EXISTS enrollments (
    id              bigserial PRIMARY KEY,
    short_name      character varying,
    long_name       character varying,
    ip_domain       character varying[],
    org_users       json,
    request_notes   text,
    admin_notes     text,
    created_at      timestamp(6) without time zone NOT NULL,
    updated_at      timestamp(6) without time zone NOT NULL
);
CREATE INDEX IF NOT EXISTS index_enrollments_on_long_name ON enrollments (long_name);
CREATE INDEX IF NOT EXISTS index_enrollments_on_short_name ON enrollments (short_name);

CREATE TABLE IF NOT EXISTS job_results (
    id              bigserial PRIMARY KEY,
    active_job_id   uuid,
    output          jsonb,
    error           jsonb,
    diagnostic      jsonb,
    created_at      timestamp(6) without time zone NOT NULL,
    updated_at      timestamp(6) without time zone NOT NULL
);
CREATE INDEX IF NOT EXISTS index_job_results_on_active_job_id ON job_results (active_job_id);

CREATE TABLE IF NOT EXISTS manifest_items (
    id                          bigserial PRIMARY KEY,
    manifest_id                 uuid,
    "row"                       integer DEFAULT 0,
    delta                       integer DEFAULT 0,
    editing                     boolean,
    deleting                    boolean,
    last_saved                  timestamp without time zone,
    last_lookup                 timestamp without time zone,
    last_submit                 timestamp without time zone,
    created_at                  timestamp(6) without time zone NOT NULL,
    updated_at                  timestamp(6) without time zone NOT NULL,
    data_status                 character varying,
    file_status                 character varying,
    ready_status                character varying,
    file_data                   json,
    repository                  character varying,
    "emma_publicationDate"      date,
    dc_title                    character varying,
    emma_version                character varying,
    "bib_seriesType"            character varying,
    bib_series                  character varying,
    "bib_seriesPosition"        character varying,
    dc_publisher                character varying,
    dc_creator                  text,
    dc_identifier               text,
    dc_relation                 text,
    dc_language                 character varying[],
    dc_rights                   character varying,
    dc_description              text,
    dc_subject                  text,
    dc_type                     character varying,
    dc_format                   character varying,
    "emma_formatFeature"        character varying[],
    "dcterms_dateAccepted"      date,
    "dcterms_dateCopyright"     character varying,
    rem_source                  character varying,
    "rem_metadataSource"        text,
    "rem_remediatedBy"          text,
    rem_complete                boolean,
    rem_coverage                text,
    "rem_remediatedAspects"     character varying[],
    "rem_textQuality"           character varying,
    rem_status                  character varying,
    "rem_remediationDate"       date,
    rem_comments                text,
    "s_accessibilityFeature"    character varying[],
    "s_accessibilityControl"    character varying[],
    "s_accessibilityHazard"     character varying[],
    "s_accessMode"              character varying[],
    "s_accessModeSufficient"    character varying[],
    "s_accessibilitySummary"    text,
    backup                      jsonb,
    last_indexed                timestamp without time zone,
    submission_id               character varying,
    field_error                 jsonb
);
CREATE INDEX IF NOT EXISTS index_manifest_items_on_manifest_id ON manifest_items (manifest_id);

CREATE TABLE IF NOT EXISTS manifests (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        character varying,
    user_id     bigint,
    created_at  timestamp(6) without time zone NOT NULL,
    updated_at  timestamp(6) without time zone NOT NULL
);
CREATE INDEX IF NOT EXISTS index_manifests_on_user_id ON manifests (user_id);

CREATE TABLE IF NOT EXISTS orgs (
    id              bigserial PRIMARY KEY,
    short_name      character varying,
    long_name       character varying,
    ip_domain       character varying[],
    provider        character varying,
    contact         bigint[],
    start_date      timestamp(6) without time zone,
    status          character varying,
    status_date     timestamp(6) without time zone,
    info            json,
    history         json,
    created_at      timestamp(6) without time zone NOT NULL,
    updated_at      timestamp(6) without time zone NOT NULL,
    -- IDS Network member mapping for keyed gateway API calls (section 4b.7).
    ids_school_id   text,
    ids_library_id  text
);
CREATE INDEX IF NOT EXISTS index_orgs_on_long_name ON orgs (long_name);
CREATE INDEX IF NOT EXISTS index_orgs_on_short_name ON orgs (short_name);
CREATE INDEX IF NOT EXISTS index_orgs_on_ids_school_id ON orgs (ids_school_id);
CREATE INDEX IF NOT EXISTS index_orgs_on_ids_library_id ON orgs (ids_library_id);

CREATE TABLE IF NOT EXISTS search_calls (
    id          bigserial PRIMARY KEY,
    query       json,
    filter      json,
    sort        json,
    page        json,
    result      json,
    user_id     bigint,
    created_at  timestamp without time zone
);
CREATE INDEX IF NOT EXISTS index_search_calls_on_user_id ON search_calls (user_id);

CREATE TABLE IF NOT EXISTS search_calls_results (
    search_call_id      bigint NOT NULL,
    search_result_id    bigint NOT NULL
);
CREATE INDEX IF NOT EXISTS index_searches_on_call_id_and_result_id
    ON search_calls_results (search_call_id, search_result_id);

CREATE TABLE IF NOT EXISTS search_results (
    id                      bigserial PRIMARY KEY,
    title                   character varying,
    description             character varying,
    format                  character varying,
    "formatVersion"         character varying,
    identifier              character varying,
    repository              character varying,
    "repositoryRecordId"    character varying
);

CREATE TABLE IF NOT EXISTS uploads (
    id              bigserial PRIMARY KEY,
    file_data       text,
    emma_data       text,
    user_id         bigint,
    repository      character varying,
    submission_id   character varying,
    fmt             character varying,
    ext             character varying,
    state           character varying,
    created_at      timestamp(6) without time zone NOT NULL,
    updated_at      timestamp(6) without time zone NOT NULL,
    phase           character varying,
    edit_state      character varying,
    edit_user       character varying,
    edit_file_data  text,
    edit_emma_data  text,
    edited_at       timestamp without time zone,
    review_user     character varying,
    review_success  boolean,
    review_comment  text,
    reviewed_at     timestamp without time zone
);
CREATE INDEX IF NOT EXISTS index_uploads_on_user_id ON uploads (user_id);

CREATE TABLE IF NOT EXISTS users (
    id                      bigserial PRIMARY KEY,
    email                   character varying DEFAULT '' NOT NULL,
    encrypted_password      character varying DEFAULT '' NOT NULL,
    reset_password_token    character varying,
    reset_password_sent_at  timestamp without time zone,
    remember_created_at     timestamp without time zone,
    created_at              timestamp(6) without time zone NOT NULL,
    updated_at              timestamp(6) without time zone NOT NULL,
    first_name              character varying,
    last_name               character varying,
    access_token            character varying,
    refresh_token           character varying,
    sign_in_count           integer DEFAULT 0 NOT NULL,
    current_sign_in_at      timestamp without time zone,
    last_sign_in_at         timestamp without time zone,
    current_sign_in_ip      character varying,
    last_sign_in_ip         character varying,
    effective_id            bigint,
    provider                character varying,
    preferred_email         character varying,
    phone                   character varying,
    address                 character varying,
    status                  character varying,
    status_date             timestamp(6) without time zone,
    org_id                  bigint,
    role                    character varying
);
CREATE INDEX IF NOT EXISTS index_users_on_effective_id ON users (effective_id);
CREATE UNIQUE INDEX IF NOT EXISTS index_users_on_email ON users (email);
CREATE INDEX IF NOT EXISTS index_users_on_org_id ON users (org_id);
CREATE UNIQUE INDEX IF NOT EXISTS index_users_on_reset_password_token ON users (reset_password_token);
