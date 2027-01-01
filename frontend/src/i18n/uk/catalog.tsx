import type { ReactNode } from 'react';
import type { Wrap } from '../messages.ts';
import { count } from './format.ts';

export const catalog = {
  feed: 'Рекомендації',
  allVideos: 'Каталог',
  sources: {
    item_based: 'Схоже на те, що вам сподобалося',
    content: 'За вашими темами',
    popular: 'Популярне',
    new: 'Нове відео',
  },
  feedEmpty: (link: Wrap) => (
    <>Нових рекомендацій поки немає. {link('Перегляньте каталог')}, там усі відео.</>
  ),
  feedEmptyAuthor:
    'Тут з’являються відео інших авторів, а нових поки немає. Ваші відео глядачі бачать у каталозі й на вашому каналі.',
  myChannel: 'Мій канал',
  chooseTopics: 'Вибрати теми',
  feedEnd: (link: Wrap) => <>Це всі рекомендації. Решта відео — {link('у каталозі')}.</>,

  searchLabel: 'Пошук відео',
  searchButton: 'Знайти',
  searchHeading: (query: string) => `Пошук: ${query}`,
  heading: 'Відео',
  categories: 'Категорії',
  allCategories: 'Усі',
  onlyTag: (tag: ReactNode, link: Wrap) => (
    <>
      Лише з тегом {tag}. {link('Прибрати тег')}
    </>
  ),
  nothingFound: (link: Wrap) => (
    <>Нічого не знайдено. Спробуйте інші слова або {link('перегляньте всі відео')}.</>
  ),
  said: (phrase: string) => `«${phrase}»`,
  saidAt: (phrase: string, time: string) => `Дивитися з ${time}: «${phrase}»`,
  empty: (link: Wrap) => <>Тут поки немає відео. {link('Додайте перше')}.</>,
  order: 'Порядок',
  sorts: {
    relevance: 'За відповідністю',
    newest: 'Спочатку нові',
    popular: 'Спочатку популярні',
  },

  channel: 'Канал',
  subscribers: (n: number) =>
    count(n, { one: 'підписник', few: 'підписники', many: 'підписників' }),
  editChannel: 'Редагувати канал',
  channelSections: 'Розділи каналу',
  onlyShorts: 'Тут лише короткі відео, вони на сусідній вкладці.',
  emptyChannel: 'На каналі ще немає опублікованих відео.',
};
