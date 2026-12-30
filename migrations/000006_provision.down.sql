DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM virtual_machines WHERE ec2_request_key IS NOT NULL) THEN
        RAISE EXCEPTION 'Managed lifecycle history exists';
    END IF;
END;
$$;
DROP INDEX ec2_one_lab;
DROP INDEX ec2_create_replay;
ALTER TABLE virtual_machines
    DROP CONSTRAINT ec2_launch_valid,
    DROP COLUMN ec2_request_key,
    DROP COLUMN ec2_launch_at,
    DROP COLUMN ec2_account,
    DROP CONSTRAINT ec2_target_valid,
    ADD CONSTRAINT ec2_target_valid CHECK (
        (ec2_target IS NULL AND ec2_attempts = 0 AND ec2_attempted_at IS NULL)
        OR (ec2_target IS NOT NULL AND ec2_attempts BETWEEN 0 AND 3 AND
            ((ec2_target = 'running' AND status = 'starting') OR
             (ec2_target = 'stopped' AND status = 'stopping')))
    ),
    DROP CONSTRAINT vm_status_valid,
    ADD CONSTRAINT vm_status_valid CHECK (
        status IN ('stopped', 'starting', 'running', 'stopping', 'error')
        OR (ec2_instance_id IS NOT NULL AND status IN ('terminating', 'terminated'))
    );

ALTER TABLE vm_events
    DROP CONSTRAINT vm_event_transition_valid,
    ADD CONSTRAINT vm_event_transition_valid CHECK (
        CASE WHEN source IS NULL THEN
            (from_status = 'stopped' AND to_status = 'starting')
            OR (from_status = 'starting' AND to_status = 'running')
            OR (from_status = 'running' AND to_status = 'stopping')
            OR (from_status = 'stopping' AND to_status = 'stopped')
        ELSE
            source IN ('ec2', 'unlink') AND from_status <> to_status
            AND from_status IN ('stopped','starting','running','stopping','terminating','terminated')
            AND to_status IN ('stopped','starting','running','stopping','terminating','terminated')
        END
    );
