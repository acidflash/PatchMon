ALTER TABLE patch_policies DROP COLUMN IF EXISTS auto_reboot;
ALTER TABLE patch_runs DROP COLUMN IF EXISTS reboot_requested_by_user_id;
ALTER TABLE patch_runs DROP COLUMN IF EXISTS reboot_requested_at;
ALTER TABLE patch_runs DROP COLUMN IF EXISTS auto_reboot;
