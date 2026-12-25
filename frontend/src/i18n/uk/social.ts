import { count, format } from './format.ts';

export const social = {
  likes: (n: number) => `Подобається · ${format.number(n)}`,
  subscribe: 'Підписатися',
  subscribed: 'Підписано',

  loadingSubscriptions: 'Завантажуємо підписки…',
  noSubscriptions: 'Ви ще не підписалися на жоден канал.',

  comments: 'Коментарі',
  send: 'Коментувати',
  yourComment: 'Ваш коментар',
  writeComment: 'Написати коментар',
  loadingComments: 'Завантажуємо коментарі…',
  noComments: 'Коментарів ще немає.',
  showNew: (n: number) =>
    `Показати ${count(n, { one: 'новий коментар', few: 'нові коментарі', many: 'нових коментарів' })}`,
  rejected: 'Відхилено',
  inReview: 'На перевірці',
  edit: 'Редагувати',
  editComment: 'Редагувати коментар',
  commentRequired: 'Напишіть коментар',
  commentLong: (max: number) => `Коментар має бути не довший за ${max} символів`,
  commentRefused: 'Цей коментар не підходить, перевірте довжину тексту',
};
