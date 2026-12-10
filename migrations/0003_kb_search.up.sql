CREATE TABLE kb_articles (
    id         BIGSERIAL PRIMARY KEY,
    title      TEXT        NOT NULL,
    body       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Full-text search indexes. A GIN index maps each word to the rows that
-- contain it, so a search does not have to read every row.
-- The expression here must match the WHERE clause in the repository exactly,
-- or Postgres will not use the index.
CREATE INDEX tickets_fts_idx ON tickets
    USING GIN (to_tsvector('english', subject || ' ' || body));

CREATE INDEX kb_articles_fts_idx ON kb_articles
    USING GIN (to_tsvector('english', title || ' ' || body));
