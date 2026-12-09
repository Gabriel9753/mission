ALTER TABLE accounts DROP CONSTRAINT accounts_theme_check;
ALTER TABLE accounts ADD CHECK (theme IN ('dark', 'light', 'system'));
ALTER TABLE accounts ADD COLUMN language text NOT NULL DEFAULT 'de' CHECK (language IN ('de', 'en'));
ALTER TABLE accounts ADD COLUMN palette text NOT NULL DEFAULT 'mint' CHECK (palette IN ('mint', 'amber', 'lavender', 'ocean'));
ALTER TABLE accounts ADD COLUMN font text NOT NULL DEFAULT 'inter' CHECK (font IN ('inter', 'mono', 'serif'));

ALTER TABLE accounts DROP CONSTRAINT accounts_focus_station_check;
ALTER TABLE accounts ADD CHECK (focus_station IN (
    'lofi-dusk', 'lofi-study', 'lofi-rain', 'lofi-tape',
    'deep-house', 'liquid-dnb', 'gaming-chilled', 'brown', 'pink', 'white'
));
