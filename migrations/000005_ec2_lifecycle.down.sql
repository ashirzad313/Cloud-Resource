-- Refuse to discard links or history that the previous schema cannot represent.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM virtual_machines WHERE ec2_instance_id IS NOT NULL)
       OR EXISTS (SELECT 1 FROM vm_events WHERE source IS NOT NULL) THEN
        RAISE EXCEPTION 'EC2 bindings or observed events still exist';
    END IF;
END;
$$;
ALTER TABLE vm_events
    DROP CONSTRAINT vm_event_transition_valid,
    DROP COLUMN source,
    ADD CONSTRAINT vm_event_transition_valid CHECK (
        (from_status = 'stopped' AND to_status = 'starting')
        OR (from_status = 'starting' AND to_status = 'running')
        OR (from_status = 'running' AND to_status = 'stopping')
        OR (from_status = 'stopping' AND to_status = 'stopped')
    );
DROP INDEX vm_ec2_instance_idx;
ALTER TABLE virtual_machines
    DROP CONSTRAINT vm_status_valid,
    DROP CONSTRAINT ec2_target_valid,
    DROP CONSTRAINT ec2_binding_valid,
    DROP COLUMN ec2_instance_id,
    DROP COLUMN ec2_state,
    DROP COLUMN ec2_observed_at,
    DROP COLUMN ec2_control_until,
    DROP COLUMN ec2_target,
    DROP COLUMN ec2_attempted_at,
    DROP COLUMN ec2_attempts,
    DROP COLUMN ec2_issue,
    ADD CONSTRAINT vm_status_valid CHECK (
        status IN ('stopped', 'starting', 'running', 'stopping', 'error')
    );
