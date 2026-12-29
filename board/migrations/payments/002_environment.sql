-- All pre-existing orders were created by the sandbox-only adapter.
ALTER TABLE report_orders ADD COLUMN live boolean NOT NULL DEFAULT false;
ALTER TABLE report_orders ADD UNIQUE (user_id, request_key, live);
ALTER TABLE report_orders DROP CONSTRAINT report_orders_user_id_request_key_key;
CREATE UNIQUE INDEX one_active_report_by_mode ON report_orders(user_id, live)
    WHERE state IN ('pending', 'paid');
DROP INDEX one_active_report;
