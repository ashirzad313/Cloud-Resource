-- A NULL instance ID keeps existing VMs on the simulator.
ALTER TABLE virtual_machines
    ADD COLUMN ec2_instance_id text,
    ADD COLUMN ec2_state text,
    ADD COLUMN ec2_observed_at timestamptz,
    ADD COLUMN ec2_control_until timestamptz,
    ADD COLUMN ec2_target text,
    ADD COLUMN ec2_attempted_at timestamptz,
    ADD COLUMN ec2_attempts integer NOT NULL DEFAULT 0,
    ADD COLUMN ec2_issue text,
    ADD CONSTRAINT ec2_binding_valid CHECK (
        (ec2_instance_id IS NULL AND ec2_state IS NULL AND ec2_observed_at IS NULL
            AND ec2_target IS NULL AND ec2_control_until IS NULL AND ec2_issue IS NULL)
        OR (ec2_instance_id IS NOT NULL AND ec2_instance_id ~ '^i-([0-9a-f]{8}|[0-9a-f]{17})$'
            AND owner_id IS NOT NULL AND ec2_state IS NOT NULL AND ec2_observed_at IS NOT NULL)
    ),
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

CREATE UNIQUE INDEX vm_ec2_instance_idx ON virtual_machines(region, ec2_instance_id)
    WHERE ec2_instance_id IS NOT NULL;

-- Observations may skip intermediate states. Keep the original constraint for
-- simulator and API transitions, and identify observed changes in the history.
ALTER TABLE vm_events
    ADD COLUMN source text,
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
