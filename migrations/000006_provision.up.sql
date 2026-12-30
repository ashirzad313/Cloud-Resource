-- Only a dedicated operator session can claim a provisioning request.
ALTER TABLE virtual_machines
    ADD COLUMN ec2_request_key uuid,
    ADD COLUMN ec2_launch_at timestamptz,
    ADD COLUMN ec2_account text,
    ADD CONSTRAINT ec2_launch_valid CHECK (
        (ec2_request_key IS NULL AND ec2_launch_at IS NULL AND ec2_account IS NULL)
        OR (ec2_request_key IS NOT NULL AND owner_id IS NOT NULL AND region = 'eu-north-1'
            AND cpu_cores = 2 AND memory_mb = 1024
            AND ((ec2_launch_at IS NULL AND ec2_account IS NULL AND ec2_instance_id IS NULL
                  AND status IN ('provisioning','error'))
                 OR (ec2_launch_at IS NOT NULL AND ec2_account IS NOT NULL
                     AND (ec2_instance_id IS NOT NULL OR status = 'provisioning'))))
    ),
    DROP CONSTRAINT vm_status_valid,
    ADD CONSTRAINT vm_status_valid CHECK (
        status IN ('stopped','starting','running','stopping','error')
        OR (status = 'provisioning' AND ec2_request_key IS NOT NULL AND ec2_instance_id IS NULL)
        OR (ec2_instance_id IS NOT NULL AND status IN ('terminating','terminated'))
    ),
    DROP CONSTRAINT ec2_target_valid,
    ADD CONSTRAINT ec2_target_valid CHECK (
        (ec2_target IS NULL AND ec2_attempts = 0 AND ec2_attempted_at IS NULL)
        OR (ec2_target IS NOT NULL AND ec2_attempts BETWEEN 0 AND 3 AND
            ((ec2_target = 'running' AND status = 'starting') OR
             (ec2_target = 'stopped' AND status = 'stopping') OR
             (ec2_target = 'terminated' AND status = 'terminating' AND ec2_request_key IS NOT NULL)))
    );

CREATE UNIQUE INDEX ec2_create_replay ON virtual_machines(owner_id,ec2_request_key);
CREATE UNIQUE INDEX ec2_one_lab ON virtual_machines ((1))
    WHERE ec2_launch_at IS NOT NULL AND status <> 'terminated';

ALTER TABLE vm_events
    DROP CONSTRAINT vm_event_transition_valid,
    ADD CONSTRAINT vm_event_transition_valid CHECK (
        CASE WHEN source IS NULL THEN
            (from_status = 'stopped' AND to_status = 'starting')
            OR (from_status = 'starting' AND to_status = 'running')
            OR (from_status = 'running' AND to_status = 'stopping')
            OR (from_status = 'stopping' AND to_status = 'stopped')
        WHEN source = 'terminate' THEN
            from_status IN ('starting','running','stopping','stopped') AND to_status = 'terminating'
        ELSE
            source IN ('ec2','unlink') AND from_status <> to_status
            AND from_status IN ('provisioning','stopped','starting','running','stopping','terminating','terminated')
            AND to_status IN ('stopped','starting','running','stopping','terminating','terminated','error')
        END
    );
