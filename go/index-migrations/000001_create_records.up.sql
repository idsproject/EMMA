-- emma-index storage (transformation-definition section 4d.2): one row per
-- index record, PostgreSQL full-text search with tsvector columns and GIN
-- indexes, all inside the "index" schema.

CREATE SCHEMA IF NOT EXISTS "index";

CREATE TABLE "index".records (
    record_id             text        PRIMARY KEY,
    repository            text        NOT NULL,
    repository_record_id  text        NOT NULL,
    format                text        NOT NULL,
    format_version        text        NOT NULL DEFAULT '',
    title_id              text        NOT NULL,
    title                 text        NOT NULL DEFAULT '',
    title_sort            text        NOT NULL DEFAULT '',
    creators              text        NOT NULL DEFAULT '',
    publisher             text        NOT NULL DEFAULT '',
    description           text        NOT NULL DEFAULT '',
    subjects              text        NOT NULL DEFAULT '',
    identifiers           text[]      NOT NULL DEFAULT '{}',
    format_features       text[]      NOT NULL DEFAULT '{}',
    a11y_features         text[]      NOT NULL DEFAULT '{}',
    collections           text[]      NOT NULL DEFAULT '{}',
    publication_date      date,
    last_remediation_date date,
    sort_date             date,
    doc                   jsonb       NOT NULL,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    tsv_all               tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english'::regconfig, title), 'A') ||
        setweight(to_tsvector('english'::regconfig, creators), 'B') ||
        setweight(to_tsvector('english'::regconfig, subjects), 'C') ||
        setweight(to_tsvector('english'::regconfig, publisher), 'C') ||
        setweight(to_tsvector('english'::regconfig, description), 'D')
    ) STORED,
    tsv_title             tsvector GENERATED ALWAYS AS (to_tsvector('english'::regconfig, title)) STORED,
    tsv_creator           tsvector GENERATED ALWAYS AS (to_tsvector('english'::regconfig, creators)) STORED,
    tsv_publisher         tsvector GENERATED ALWAYS AS (to_tsvector('english'::regconfig, publisher)) STORED
);

CREATE INDEX records_tsv_all_idx         ON "index".records USING gin (tsv_all);
CREATE INDEX records_tsv_title_idx       ON "index".records USING gin (tsv_title);
CREATE INDEX records_tsv_creator_idx     ON "index".records USING gin (tsv_creator);
CREATE INDEX records_tsv_publisher_idx   ON "index".records USING gin (tsv_publisher);
CREATE INDEX records_identifiers_idx     ON "index".records USING gin (identifiers);
CREATE INDEX records_format_features_idx ON "index".records USING gin (format_features);
CREATE INDEX records_a11y_features_idx   ON "index".records USING gin (a11y_features);
CREATE INDEX records_collections_idx     ON "index".records USING gin (collections);
CREATE INDEX records_repo_rid_format_idx ON "index".records (repository, repository_record_id, format);
CREATE INDEX records_format_idx          ON "index".records (format);
CREATE INDEX records_title_id_idx        ON "index".records (title_id);
CREATE INDEX records_title_sort_idx      ON "index".records (title_sort, record_id);
CREATE INDEX records_publication_idx     ON "index".records (publication_date DESC NULLS LAST, record_id);
CREATE INDEX records_remediation_idx     ON "index".records (last_remediation_date DESC NULLS LAST, record_id);
CREATE INDEX records_sort_date_idx       ON "index".records (sort_date DESC NULLS LAST, record_id);
