-- +goose Up
-- The name in English. The page shows the Ukrainian one while it is null.
ALTER TABLE categories ADD COLUMN name_en text;
-- A default category that an administrator has renamed can mean something else now.
UPDATE categories c SET name_en = t.name_en
FROM (VALUES
    ('education', 'Освіта', 'Education'),
    ('science-tech', 'Наука й технології', 'Science and technology'),
    ('games', 'Ігри', 'Games'),
    ('music', 'Музика', 'Music'),
    ('film-animation', 'Кіно та анімація', 'Film and animation'),
    ('sport', 'Спорт', 'Sport'),
    ('travel', 'Подорожі', 'Travel'),
    ('cooking', 'Кулінарія', 'Cooking'),
    ('news', 'Новини й суспільство', 'News and society'),
    ('humor', 'Гумор', 'Humour'),
    ('diy', 'Своїми руками', 'DIY'),
    ('animals', 'Тварини', 'Animals')
) AS t (slug, name, name_en)
WHERE c.slug = t.slug AND c.name = t.name;

-- An automatic reason is a code now, and the page has its text in every language.
-- What moderators have written stays as it is.
UPDATE content_checks k SET reason = t.code
FROM (VALUES
    ('no_violations', 'Порушень не знайдено.'),
    ('reported_before', 'Попередню версію відхилено через скарги глядачів, тому нову теж має переглянути модератор.'),
    ('video_violation', 'Перевірка знайшла у відео порушення правил платформи.'),
    ('video_title', 'Назва порушує правила платформи. Змініть її, і відео перевірять ще раз.'),
    ('video_description', 'Опис порушує правила платформи. Змініть його, і відео перевірять ще раз.'),
    ('video_tags', 'Теги порушують правила платформи. Змініть їх, і відео перевірять ще раз.'),
    ('video_frames', 'У відео є кадри, які порушують правила платформи.'),
    ('video_not_checked', 'Автоматична перевірка не змогла обробити це відео.'),
    ('comment_violation', 'Коментар порушує правила платформи. Змініть текст, і коментар перевірять ще раз.'),
    ('comment_not_checked', 'Автоматична перевірка не змогла обробити цей коментар.'),
    ('channel_violation', 'Назва або опис каналу порушує правила платформи. Змініть їх, і канал перевірять ще раз.'),
    ('channel_title', 'Назва каналу порушує правила платформи. Змініть її, і канал перевірять ще раз.'),
    ('channel_description', 'Опис каналу порушує правила платформи. Змініть його, і канал перевірять ще раз.'),
    ('channel_not_checked', 'Автоматична перевірка не змогла обробити назву й опис каналу.'),
    ('playlist_title', 'Назва плейлиста порушує правила платформи. Змініть її, і плейлист перевірять ще раз.'),
    ('playlist_not_checked', 'Автоматична перевірка не змогла обробити назву плейлиста.')
) AS t (code, reason)
WHERE k.reason = t.reason;
-- Here the only automatic text is the answer of a moderator who has not written one.
UPDATE review_cases SET reason = 'no_violations' WHERE reason = 'Порушень не знайдено.';

-- +goose Down
UPDATE review_cases SET reason = 'Порушень не знайдено.' WHERE reason = 'no_violations';
UPDATE content_checks k SET reason = t.reason
FROM (VALUES
    ('no_violations', 'Порушень не знайдено.'),
    ('reported_before', 'Попередню версію відхилено через скарги глядачів, тому нову теж має переглянути модератор.'),
    ('video_violation', 'Перевірка знайшла у відео порушення правил платформи.'),
    ('video_title', 'Назва порушує правила платформи. Змініть її, і відео перевірять ще раз.'),
    ('video_description', 'Опис порушує правила платформи. Змініть його, і відео перевірять ще раз.'),
    ('video_tags', 'Теги порушують правила платформи. Змініть їх, і відео перевірять ще раз.'),
    ('video_frames', 'У відео є кадри, які порушують правила платформи.'),
    ('video_not_checked', 'Автоматична перевірка не змогла обробити це відео.'),
    ('comment_violation', 'Коментар порушує правила платформи. Змініть текст, і коментар перевірять ще раз.'),
    ('comment_not_checked', 'Автоматична перевірка не змогла обробити цей коментар.'),
    ('channel_violation', 'Назва або опис каналу порушує правила платформи. Змініть їх, і канал перевірять ще раз.'),
    ('channel_title', 'Назва каналу порушує правила платформи. Змініть її, і канал перевірять ще раз.'),
    ('channel_description', 'Опис каналу порушує правила платформи. Змініть його, і канал перевірять ще раз.'),
    ('channel_not_checked', 'Автоматична перевірка не змогла обробити назву й опис каналу.'),
    ('playlist_title', 'Назва плейлиста порушує правила платформи. Змініть її, і плейлист перевірять ще раз.'),
    ('playlist_not_checked', 'Автоматична перевірка не змогла обробити назву плейлиста.')
) AS t (code, reason)
WHERE k.reason = t.code;
ALTER TABLE categories DROP COLUMN name_en;
