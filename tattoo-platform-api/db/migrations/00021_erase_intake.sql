-- Erasing a lead that has no client: a visitor's request to be forgotten, spam, or images
-- nobody may keep. 00020 withheld DELETE on intakes, because the app only archived leads.
--
-- The rows of intake_assets go by the foreign key's cascade, so app_runtime still cannot
-- delete one by itself. That a lead with a client is not erased this way is the service's
-- rule: its queries lock the lead and check first.
--
-- Additive for the image that is still running, which never deletes a lead.

-- +goose Up
GRANT DELETE ON intakes TO app_runtime;

-- +goose Down
REVOKE DELETE ON intakes FROM app_runtime;
