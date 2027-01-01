-- Preserve completed historical labs. Unfinished approved launches remain
-- discoverable even if a process exits between termination and the EBS check.
ALTER TABLE virtual_machines ADD COLUMN ec2_cleanup_pending boolean NOT NULL DEFAULT false;
UPDATE virtual_machines SET ec2_cleanup_pending = true
    WHERE ec2_launch_at IS NOT NULL AND status <> 'terminated';
ALTER TABLE virtual_machines ADD CONSTRAINT ec2_cleanup_valid CHECK (
    (ec2_cleanup_pending AND ec2_launch_at IS NOT NULL)
    OR (NOT ec2_cleanup_pending AND (ec2_launch_at IS NULL OR status = 'terminated'))
);
DROP INDEX ec2_one_lab;
CREATE UNIQUE INDEX ec2_one_lab ON virtual_machines ((1)) WHERE ec2_cleanup_pending;
