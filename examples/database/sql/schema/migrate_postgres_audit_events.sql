-- Run once on the original schema.
BEGIN;
ALTER TABLE frame_record_audit
    DROP CONSTRAINT frame_record_audit_pkey,
    ADD COLUMN event_id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY;
CREATE INDEX frame_record_audit_record_idx ON frame_record_audit (record_id);
COMMIT;
