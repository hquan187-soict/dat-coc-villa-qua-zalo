-- 006_property_pricing.sql
-- Server-side deposit quote: CTV no longer sends depositAmount. Per-room nightly rates
-- (weekend = Friday + Saturday nights) + dated overrides (Tet, 30/4, 2/9...) + deposit %.
-- Rates are capped at 1e9 VND so 64 rooms x 30 nights stays within VietQR Tag 54 (13 digits).
-- NOT NULL hold_locks.total_amount assumes an empty hold_locks at deploy (holds live <= 18').

BEGIN;

-- Lets child tables pin (property_id, host_id) together: RLS WITH CHECK only proves host_id is
-- the caller, the composite FK proves the property really belongs to that host.
ALTER TABLE properties ADD CONSTRAINT properties_id_host_id_key UNIQUE (id, host_id);

CREATE TABLE IF NOT EXISTS property_pricing (
    property_id     BIGINT PRIMARY KEY,
    host_id         BIGINT   NOT NULL,
    weekday_rate    BIGINT   NOT NULL CHECK (weekday_rate BETWEEN 1 AND 1000000000),
    weekend_rate    BIGINT   NOT NULL CHECK (weekend_rate BETWEEN 1 AND 1000000000),
    deposit_percent SMALLINT NOT NULL CHECK (deposit_percent BETWEEN 1 AND 100),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (property_id, host_id) REFERENCES properties (id, host_id)
);

ALTER TABLE property_pricing ENABLE ROW LEVEL SECURITY;
ALTER TABLE property_pricing FORCE ROW LEVEL SECURITY;

CREATE POLICY property_pricing_host_isolation ON property_pricing
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- One rate per property per night; beats weekday/weekend for that night.
CREATE TABLE IF NOT EXISTS property_rate_overrides (
    property_id BIGINT NOT NULL,
    host_id     BIGINT NOT NULL,
    night       DATE   NOT NULL,
    rate        BIGINT NOT NULL CHECK (rate BETWEEN 1 AND 1000000000),
    PRIMARY KEY (property_id, night),
    FOREIGN KEY (property_id, host_id) REFERENCES properties (id, host_id)
);

ALTER TABLE property_rate_overrides ENABLE ROW LEVEL SECURITY;
ALTER TABLE property_rate_overrides FORCE ROW LEVEL SECURITY;

CREATE POLICY property_rate_overrides_host_isolation ON property_rate_overrides
    USING (host_id = current_setting('app.current_host_id')::BIGINT);

-- Quoted stay total; required_amount (deposit) is a share of it.
ALTER TABLE hold_locks
    ADD COLUMN total_amount BIGINT NOT NULL,
    ADD CONSTRAINT hold_locks_total_covers_deposit CHECK (total_amount >= required_amount);

COMMIT;
