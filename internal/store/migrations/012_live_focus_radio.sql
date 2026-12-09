ALTER TABLE accounts DROP CONSTRAINT accounts_focus_station_check;
ALTER TABLE accounts ADD CHECK (focus_station IN (
    'lofi-dusk', 'lofi-study', 'lofi-rain', 'lofi-tape',
    'deep-house', 'liquid-dnb', 'gaming-chilled', 'brown', 'pink', 'white',
    'live-deep-house', 'live-bassdrive', 'live-lofi'
));
