ALTER TABLE payment_method_masters
    ADD COLUMN IF NOT EXISTS image_path VARCHAR(255);
