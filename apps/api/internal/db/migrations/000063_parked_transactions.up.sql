-- Transactions whose getTransaction call kept failing in the indexer
-- (issue #780). A row stays until the transaction is fetched and stored as an
-- invocation. requeued_at is set by POST /api/v1/indexer/parked/requeue and
-- cleared when the retry fails again.
CREATE TABLE IF NOT EXISTS parked_transactions (
    id            BIGSERIAL   PRIMARY KEY,
    network       TEXT        NOT NULL DEFAULT '',
    contract_id   TEXT        NOT NULL,
    tx_hash       TEXT        NOT NULL,
    error_message TEXT        NOT NULL,
    attempts      INTEGER     NOT NULL DEFAULT 1,
    requeued_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (network, tx_hash)
);

CREATE INDEX IF NOT EXISTS parked_transactions_requeued_idx
    ON parked_transactions (contract_id)
    WHERE requeued_at IS NOT NULL;
