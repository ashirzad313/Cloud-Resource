-- Stop old writers during cutover. Renaming the key also prevents a legacy
-- lab from claiming a new request using its old SQL.
ALTER TABLE virtual_machines RENAME COLUMN ec2_request_key TO request_key;
ALTER TABLE virtual_machines
    DROP CONSTRAINT ec2_launch_valid,
    DROP CONSTRAINT vm_status_valid,
    ADD COLUMN provider text NOT NULL DEFAULT 'simulated',
    ADD COLUMN management_mode text NOT NULL DEFAULT 'managed',
    ADD COLUMN requested jsonb,
    ADD COLUMN profile jsonb,
    ADD COLUMN provisioning_issue text,
    ADD COLUMN expires_at timestamptz;
ALTER INDEX ec2_create_replay RENAME TO vm_create_replay;

-- These constants describe history only. Preserve the old shape for recovery.
UPDATE virtual_machines SET provider='aws',
    management_mode=CASE WHEN request_key IS NULL THEN 'imported' ELSE 'managed' END,
    profile='{"version":1,"instance_type":"t3.micro","region":"eu-north-1","cpu_cores":2,"memory_mb":1024}',
    requested=CASE WHEN request_key IS NOT NULL THEN jsonb_build_object('provider','aws','name',name) END,
    expires_at=CASE WHEN ec2_cleanup_pending THEN now() END
WHERE request_key IS NOT NULL OR ec2_instance_id IS NOT NULL;
-- An accepted row in the old API was never permission to launch.
UPDATE virtual_machines SET status='error', provisioning_issue='legacy_request_unapproved'
WHERE status='provisioning' AND ec2_launch_at IS NULL;

ALTER TABLE virtual_machines
    ADD CONSTRAINT vm_status_valid CHECK (
        status IN ('stopped','starting','running','stopping','error')
        OR (status='provisioning' AND request_key IS NOT NULL AND ec2_instance_id IS NULL)
        OR (status IN ('terminating','terminated') AND (provider='simulated' OR ec2_instance_id IS NOT NULL))
    ),
    ADD CONSTRAINT vm_provider_valid CHECK (
        (provider='simulated' AND management_mode='managed' AND ec2_instance_id IS NULL
          AND ec2_launch_at IS NULL AND ec2_account IS NULL AND expires_at IS NULL)
        OR (provider='aws' AND region='eu-north-1' AND owner_id IS NOT NULL
            AND (profile->>'region'=region AND (profile->>'cpu_cores')::int=cpu_cores
                AND (profile->>'memory_mb')::int=memory_mb AND length(profile->>'instance_type')>0) IS TRUE
            AND ((management_mode='imported' AND ec2_instance_id IS NOT NULL
                  AND ec2_launch_at IS NULL AND ec2_account IS NULL AND expires_at IS NULL)
              OR (management_mode='managed' AND request_key IS NOT NULL AND
                  ((ec2_launch_at IS NULL AND ec2_account IS NULL AND ec2_instance_id IS NULL
                    AND status IN ('provisioning','error'))
                   OR (ec2_launch_at IS NOT NULL AND ec2_account IS NOT NULL
                       AND (ec2_instance_id IS NOT NULL OR status='provisioning'))))))
    );

-- Cover admission as well as dispatch. The existing ec2_one_lab index
-- continues to hold the reservation through termination and EBS verification.
CREATE UNIQUE INDEX one_live_vm ON virtual_machines ((1))
    WHERE provider='aws' AND management_mode='managed' AND (status='provisioning' OR ec2_cleanup_pending);

CREATE TABLE launch_permits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id uuid NOT NULL REFERENCES users(id),
    account text NOT NULL CHECK (account ~ '^[0-9]{12}$'),
    profile jsonb NOT NULL,
    valid_until timestamptz NOT NULL DEFAULT clock_timestamp()+interval '5 minutes'
);

CREATE TABLE provisioning_operations (
    vm_id uuid PRIMARY KEY REFERENCES virtual_machines(id) ON DELETE CASCADE,
    permit_id uuid UNIQUE REFERENCES launch_permits(id),
    phase text NOT NULL DEFAULT 'queued' CHECK (phase IN ('queued','sent','monitor','done','failed')),
    resolved jsonb,
    simulated_state text CHECK (simulated_state IN ('running','stopped','terminated')),
    lease_id uuid,
    lease_until timestamptz,
    failures integer NOT NULL DEFAULT 0 CHECK (failures>=0),
    next_attempt timestamptz NOT NULL DEFAULT now(),
    CHECK ((lease_id IS NULL) = (lease_until IS NULL)),
    CHECK (phase <> 'queued' OR resolved IS NULL)
);
CREATE INDEX pending_operations ON provisioning_operations(next_attempt)
    WHERE phase IN ('queued','sent','monitor');
-- Only discover, observe and clean up previously dispatched work.
INSERT INTO provisioning_operations(vm_id,phase)
    SELECT id, CASE WHEN ec2_instance_id IS NULL THEN 'sent' ELSE 'monitor' END
    FROM virtual_machines WHERE ec2_cleanup_pending;

-- Older simulations need observation only. Imported VMs stay excluded
-- from both automated executors until explicitly unlinked.
INSERT INTO provisioning_operations(vm_id,phase,simulated_state)
    SELECT id,'monitor',CASE WHEN status IN ('stopping','running') THEN 'running' ELSE 'stopped' END
    FROM virtual_machines WHERE provider='simulated' OR management_mode='imported';

ALTER TABLE vm_events DROP CONSTRAINT vm_event_transition_valid,
    ADD CONSTRAINT vm_event_transition_valid CHECK (
        CASE WHEN source IS NULL THEN
            (from_status='stopped' AND to_status='starting')
            OR (from_status='starting' AND to_status='running')
            OR (from_status='running' AND to_status='stopping')
            OR (from_status='stopping' AND to_status='stopped')
            OR (from_status='terminating' AND to_status='terminated')
        WHEN source='terminate' THEN
            from_status IN ('starting','running','stopping','stopped') AND to_status='terminating'
        WHEN source='provision' THEN
            from_status='provisioning' AND to_status IN ('running','error')
        ELSE
            source IN ('ec2','unlink') AND from_status <> to_status
            AND from_status IN ('provisioning','stopped','starting','running','stopping','terminating','terminated')
            AND to_status IN ('stopped','starting','running','stopping','terminating','terminated','error')
        END
    );

-- Even a mistaken API DELETE must never discard the reservation, identity
-- or recovery record of an AWS resource.
CREATE FUNCTION guard_vm_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.provider <> 'simulated' OR OLD.status NOT IN ('stopped','terminated') THEN
        RAISE EXCEPTION 'VM is not eligible for local deletion';
    END IF;
    RETURN OLD;
END $$;
CREATE TRIGGER vm_delete_guard BEFORE DELETE ON virtual_machines
    FOR EACH ROW EXECUTE FUNCTION guard_vm_delete();
