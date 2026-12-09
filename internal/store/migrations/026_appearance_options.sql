ALTER TABLE accounts DROP CONSTRAINT accounts_theme_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_theme_check CHECK (theme IN ('dark', 'light', 'sepia', 'system'));

ALTER TABLE accounts DROP CONSTRAINT accounts_palette_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_palette_check
    CHECK (palette IN ('mint', 'amber', 'lavender', 'ocean', 'rose', 'pine', 'indigo', 'copper'));

ALTER TABLE accounts DROP CONSTRAINT accounts_font_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_font_check CHECK (font IN ('inter', 'mono', 'serif', 'atkinson'));
