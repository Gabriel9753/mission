ALTER TABLE goals ADD COLUMN created_at timestamptz;
ALTER TABLE goals ALTER COLUMN created_at SET DEFAULT now();
