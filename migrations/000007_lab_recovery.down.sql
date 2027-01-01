DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM virtual_machines WHERE ec2_cleanup_pending) THEN
        RAISE EXCEPTION 'Finish pending lab cleanup before rollback';
    END IF;
END;
$$;
DROP INDEX ec2_one_lab;
CREATE UNIQUE INDEX ec2_one_lab ON virtual_machines ((1))
    WHERE ec2_launch_at IS NOT NULL AND status <> 'terminated';
ALTER TABLE virtual_machines
    DROP CONSTRAINT ec2_cleanup_valid,
    DROP COLUMN ec2_cleanup_pending;
