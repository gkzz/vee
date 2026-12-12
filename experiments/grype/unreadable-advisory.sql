-- Run only against a disposable copy of the pinned Grype database.
-- Give one affected-package row its own blob so shared records stay intact.
.bail on
BEGIN;
CREATE TEMP TABLE fixture_target (id INTEGER);
INSERT INTO fixture_target
SELECT a.id
FROM affected_package_handles AS a
JOIN packages AS p ON a.package_id = p.id
JOIN vulnerability_handles AS v ON a.vulnerability_id = v.id
WHERE p.name = 'github.com/gogo/protobuf'
  AND v.name = 'GHSA-c3h9-896r-86jm'
  AND v.provider_id = 'github';
CREATE TEMP TABLE fixture_control (count INTEGER CHECK (count = 1));
INSERT INTO fixture_control SELECT count(*) FROM fixture_target;
INSERT INTO blobs (value) VALUES ('{');
UPDATE affected_package_handles
SET blob_id = last_insert_rowid()
WHERE id IN (SELECT id FROM fixture_target);
COMMIT;
