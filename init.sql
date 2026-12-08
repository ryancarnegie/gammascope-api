-- GammaScope database layout.
-- Postgres runs this file ONCE, the first time the database is created.

-- One row per scanner refresh.
CREATE TABLE scans (
    id          BIGSERIAL PRIMARY KEY,                -- 1, 2, 3... assigned automatically
    scanned_at  TIMESTAMPTZ NOT NULL DEFAULT now()    -- when the scan happened (with time zone)
);

-- One row per ticker in each scan.
CREATE TABLE scan_results (
    id           BIGSERIAL PRIMARY KEY,
    scan_id      BIGINT NOT NULL REFERENCES scans(id) ON DELETE CASCADE,  -- which scan this belongs to
    ticker       TEXT NOT NULL,
    grp          TEXT,                                -- sector group, e.g. Semis
    price        NUMERIC(12,2) NOT NULL,
    pct_change   NUMERIC(8,2),
    pop_score    NUMERIC(5,1) NOT NULL,
    rvol         NUMERIC(8,2),
    halted       BOOLEAN NOT NULL DEFAULT false,
    why_tag      TEXT,                                -- AI catalyst tag, if any
    why_headline TEXT,
    metrics      JSONB NOT NULL DEFAULT '{}'::jsonb,  -- every other indicator (coil, GEX_M, wall, flow...)
    UNIQUE (scan_id, ticker)                          -- a ticker appears once per scan
);

-- Indexes: make the common lookups fast instead of reading the whole table.
CREATE INDEX scan_results_ticker_idx ON scan_results (ticker, scan_id DESC);  -- "NVDA's history"
CREATE INDEX scans_time_idx          ON scans (scanned_at DESC);              -- "the latest scan"
