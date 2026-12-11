-- Preserve legacy VMs without assigning them to an arbitrary customer.
-- All new API-created VMs receive a verified, non-null owner ID.
ALTER TABLE virtual_machines
    ADD COLUMN owner_id UUID,
    ADD CONSTRAINT vm_owner_fk FOREIGN KEY (owner_id)
        REFERENCES users(id) ON DELETE RESTRICT;

CREATE INDEX vm_owner_created_id_idx
    ON virtual_machines (owner_id, created_at, id);
