import type { ReactNode } from 'react';
import type { Wrap } from '../messages.ts';
import { count } from './format.ts';

export const catalog = {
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
  emptyChannel: 'На каналі ще немає опублікованих відео.',
};
