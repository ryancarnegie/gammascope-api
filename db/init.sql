-- GammaScope database layout.
-- Postgres runs this file ONCE, the first time the database is created.

-- One row per scanner refresh.
CREATE TABLE scans (
    id          BIGSERIAL PRIMARY KEY,
    scanned_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One row per ticker in each scan.
CREATE TABLE scan_results (
    id           BIGSERIAL PRIMARY KEY,
    scan_id      BIGINT NOT NULL REFERENCES scans(id) ON DELETE CASCADE,
    ticker       TEXT NOT NULL,
    grp          TEXT,
    price        NUMERIC(12,2) NOT NULL,
    pct_change   NUMERIC(8,2),
    pop_score    NUMERIC(5,1) NOT NULL,
    rvol         NUMERIC(8,2),
    halted       BOOLEAN NOT NULL DEFAULT false,
    why_tag      TEXT,
    why_headline TEXT,
    metrics      JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (scan_id, ticker)
);

-- Indexes: make the common lookups fast.
CREATE INDEX scan_results_ticker_idx ON scan_results (ticker, scan_id DESC);
CREATE INDEX scans_time_idx          ON scans (scanned_at DESC);