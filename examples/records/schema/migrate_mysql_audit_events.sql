-- Replace the primary key and its foreign-key index in one InnoDB DDL statement.
ALTER TABLE frame_record_audit
    ADD INDEX frame_record_audit_record_idx (record_id),
    DROP PRIMARY KEY,
    ADD COLUMN event_id BIGINT AUTO_INCREMENT PRIMARY KEY;
