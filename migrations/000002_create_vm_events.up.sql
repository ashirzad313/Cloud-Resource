-- Record committed lifecycle transitions for existing VM resources.
CREATE TABLE vm_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    vm_id UUID NOT NULL REFERENCES virtual_machines(id) ON DELETE CASCADE,
    from_status VARCHAR(20) NOT NULL,
    to_status VARCHAR(20) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,

    CONSTRAINT vm_event_transition_valid CHECK (
        (from_status = 'stopped' AND to_status = 'starting')
        OR (from_status = 'starting' AND to_status = 'running')
        OR (from_status = 'running' AND to_status = 'stopping')
        OR (from_status = 'stopping' AND to_status = 'stopped')
    )
);

CREATE INDEX vm_events_vm_id_id_idx ON vm_events (vm_id, id);
