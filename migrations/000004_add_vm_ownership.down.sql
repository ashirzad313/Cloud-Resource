-- WARNING: removes resource ownership metadata. Not run automatically.
DROP INDEX vm_owner_created_id_idx;
ALTER TABLE virtual_machines DROP COLUMN owner_id;
