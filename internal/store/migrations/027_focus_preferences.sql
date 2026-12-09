ALTER TABLE accounts ADD COLUMN focus_modules jsonb NOT NULL DEFAULT '[
    {"id":"notes","visible":true},
    {"id":"audio","visible":true},
    {"id":"pomodoro","visible":true},
    {"id":"checklist","visible":true},
    {"id":"capture","visible":true}
]'::jsonb CHECK (jsonb_typeof(focus_modules) = 'array');

ALTER TABLE pomodoro_phases ADD COLUMN was_reset boolean NOT NULL DEFAULT false
    CHECK (NOT was_reset OR finished_at IS NOT NULL);
