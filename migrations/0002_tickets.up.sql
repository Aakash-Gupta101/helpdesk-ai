CREATE TABLE tickets (
    id             BIGSERIAL PRIMARY KEY,
    subject        TEXT        NOT NULL,
    body           TEXT        NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'open'
                   CHECK (status IN ('open', 'in_progress', 'waiting_customer', 'resolved', 'closed')),
    -- Defaults before triage: medium and other (course, lesson 23.3).
    priority       TEXT        NOT NULL DEFAULT 'medium'
                   CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    category       TEXT        NOT NULL DEFAULT 'other'
                   CHECK (category IN ('billing', 'technical', 'account', 'other')),
    customer_id    BIGINT      NOT NULL REFERENCES users (id),
    assignee_id    BIGINT      REFERENCES users (id), -- NULL = unassigned
    triage_status  TEXT        NOT NULL DEFAULT 'pending'
                   CHECK (triage_status IN ('pending', 'done', 'failed')),
    first_reply_at TIMESTAMPTZ,
    resolved_at    TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX tickets_customer_id_idx ON tickets (customer_id);
CREATE INDEX tickets_status_idx ON tickets (status);
CREATE INDEX tickets_assignee_id_idx ON tickets (assignee_id);

CREATE TABLE messages (
    id         BIGSERIAL PRIMARY KEY,
    ticket_id  BIGINT      NOT NULL REFERENCES tickets (id) ON DELETE CASCADE,
    author_id  BIGINT      NOT NULL REFERENCES users (id),
    body       TEXT        NOT NULL,
    internal   BOOLEAN     NOT NULL DEFAULT false, -- staff-only note when true
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX messages_ticket_id_idx ON messages (ticket_id);
