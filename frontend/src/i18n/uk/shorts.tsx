import type { Wrap } from '../messages.ts';
import { format } from './format.ts';

export const shorts = {
  title: 'Короткі',
  next: 'Наступне відео',
  previous: 'Попереднє відео',
  comments: (n: number) => `Коментарі · ${format.number(n)}`,
  closeComments: 'Закрити коментарі',
  link: 'Посилання',
  linkCopied: 'Посилання скопійовано.',
  linkNotCopied: 'Не вдалося скопіювати посилання. Скопіюйте адресу сторінки.',
  empty: (link: Wrap) => <>Нових коротких відео поки немає. {link('Перегляньте каталог')}.</>,
  end: (link: Wrap) => <>Це всі короткі відео. Решта відео — {link('у каталозі')}.</>,
  emptyChannel: 'На каналі ще немає коротких відео.',
};
