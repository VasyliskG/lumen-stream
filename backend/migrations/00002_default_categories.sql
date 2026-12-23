-- +goose Up
INSERT INTO categories (slug, name) VALUES
    ('education', 'Освіта'),
    ('science-tech', 'Наука й технології'),
    ('games', 'Ігри'),
    ('music', 'Музика'),
    ('film-animation', 'Кіно та анімація'),
    ('sport', 'Спорт'),
    ('travel', 'Подорожі'),
    ('cooking', 'Кулінарія'),
    ('news', 'Новини й суспільство'),
    ('humor', 'Гумор'),
    ('diy', 'Своїми руками'),
    ('animals', 'Тварини')
ON CONFLICT (slug) DO NOTHING;

-- +goose Down
DELETE FROM categories WHERE slug IN (
    'education', 'science-tech', 'games', 'music', 'film-animation', 'sport',
    'travel', 'cooking', 'news', 'humor', 'diy', 'animals'
);
