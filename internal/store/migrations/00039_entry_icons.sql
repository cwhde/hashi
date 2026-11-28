-- +goose Up
-- Bugs 199/200: every public layout entry can carry an icon (an endpoint's too), and Hashi's admin service becomes the
-- apps switch of Hashi's own entry, off until the owner turns it on (system services were never shown).
CREATE TABLE app_icons_v39 (
    app           TEXT PRIMARY KEY,
    service_id    TEXT UNIQUE REFERENCES services (id) ON DELETE CASCADE,
    dns_record_id TEXT UNIQUE REFERENCES dns_records (id) ON DELETE CASCADE,
    endpoint_id   TEXT UNIQUE REFERENCES monitor_endpoints (id) ON DELETE CASCADE,
    mode          TEXT NOT NULL CHECK (mode IN ('auto', 'upload', 'library')),
    library_ref   TEXT NOT NULL DEFAULT '',
    content_type  TEXT NOT NULL DEFAULT '',
    etag          TEXT NOT NULL DEFAULT '',
    light_type    TEXT NOT NULL DEFAULT '',
    light_etag    TEXT NOT NULL DEFAULT '',
    found         TEXT NOT NULL DEFAULT '',
    checked_at    INTEGER NOT NULL DEFAULT 0,
    CHECK ((service_id IS NOT NULL) + (dns_record_id IS NOT NULL) + (endpoint_id IS NOT NULL) = 1)
) STRICT;
INSERT INTO app_icons_v39 (app, service_id, dns_record_id, mode, library_ref, content_type, etag, light_type, light_etag, found, checked_at)
SELECT app, service_id, dns_record_id, mode, library_ref, content_type, etag, light_type, light_etag, found, checked_at FROM app_icons;
DROP TABLE app_icons;
ALTER TABLE app_icons_v39 RENAME TO app_icons;
UPDATE services SET dashboard_visible = 0 WHERE origin = 'system';

-- +goose Down
DELETE FROM app_icons WHERE endpoint_id IS NOT NULL;
CREATE TABLE app_icons_v38 (
    app           TEXT PRIMARY KEY,
    service_id    TEXT UNIQUE REFERENCES services (id) ON DELETE CASCADE,
    dns_record_id TEXT UNIQUE REFERENCES dns_records (id) ON DELETE CASCADE,
    mode          TEXT NOT NULL CHECK (mode IN ('auto', 'upload', 'library')),
    library_ref   TEXT NOT NULL DEFAULT '',
    content_type  TEXT NOT NULL DEFAULT '',
    etag          TEXT NOT NULL DEFAULT '',
    light_type    TEXT NOT NULL DEFAULT '',
    light_etag    TEXT NOT NULL DEFAULT '',
    found         TEXT NOT NULL DEFAULT '',
    checked_at    INTEGER NOT NULL DEFAULT 0,
    CHECK ((service_id IS NULL) <> (dns_record_id IS NULL))
) STRICT;
INSERT INTO app_icons_v38 SELECT app, service_id, dns_record_id, mode, library_ref, content_type, etag, light_type, light_etag, found, checked_at FROM app_icons;
DROP TABLE app_icons;
ALTER TABLE app_icons_v38 RENAME TO app_icons;
