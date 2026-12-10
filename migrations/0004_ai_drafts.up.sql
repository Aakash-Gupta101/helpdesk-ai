CREATE TABLE ai_drafts (
    id                 BIGSERIAL PRIMARY KEY,
    ticket_id          BIGINT      NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    suggested_category TEXT        NOT NULL
                       CHECK (suggested_category IN ('billing', 'technical', 'account', 'other')),
    suggested_priority TEXT        NOT NULL
                       CHECK (suggested_priority IN ('low', 'medium', 'high', 'urgent')),
    reply              TEXT        NOT NULL,
    summary            TEXT        NOT NULL DEFAULT '',
    status             TEXT        NOT NULL DEFAULT 'pending_review'
                       CHECK (status IN ('pending_review', 'approved', 'rejected')),
    reviewed_by        BIGINT      REFERENCES users (id),
    reject_reason      TEXT        NOT NULL DEFAULT '',
    model              TEXT        NOT NULL,
    steps              INT         NOT NULL, -- model calls used
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- "Latest draft for a ticket" is the common lookup.
CREATE INDEX ai_drafts_ticket_id_idx ON ai_drafts (ticket_id, id DESC);

-- Resume looks for tickets still waiting for triage at startup.
CREATE INDEX tickets_triage_status_idx ON tickets (triage_status);
