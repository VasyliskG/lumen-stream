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

  // Replies
  reply: 'Відповісти',
  replyTo: (author: string) => `Відповісти на коментар, автор ${author}`,
  yourReply: (author: string) => `Ваша відповідь. Кому: ${author}`,
  sendReply: 'Надіслати відповідь',
  showReplies: (n: number) =>
    `Показати ${count(n, { one: 'відповідь', few: 'відповіді', many: 'відповідей' })}`,
  showOwnReplies: 'Показати ваші неопубліковані відповіді',
  hideReplies: 'Сховати відповіді',
  moreReplies: 'Показати ще відповіді',
  newReplies: (n: number) =>
    `Показати ${count(n, { one: 'нову відповідь', few: 'нові відповіді', many: 'нових відповідей' })}`,
  loadingReplies: 'Завантажуємо відповіді…',
  replies: (author: string) => `Відповіді на коментар, автор ${author}`,
  repliesToDeleted: 'Відповіді на видалений коментар',
  commentDeleted: 'Коментар видалено',
  commentGone: 'Цей коментар уже недоступний.',

  // Reports of viewers
  report: 'Поскаржитися',
  reportComment: (author: string) => `Поскаржитися на коментар, автор ${author}`,
  reportTitles: {
    post: 'Поскаржитися на допис',
    video: 'Поскаржитися на відео',
    comment: 'Поскаржитися на коментар',
  },
  reportReason: 'Що порушено',
  chooseReason: 'Виберіть причину',
  reportReasons: {
    spam: 'Спам або реклама',
    insult: 'Образи чи мова ворожнечі',
    violence: 'Насильство',
    sexual: 'Відверті сцени',
    dangerous: 'Небезпечні дії',
    copyright: 'Чужий матеріал',
    other: 'Інше',
  },
  reportReasonRequired: 'Виберіть, що порушено',
  reportDetails: 'Пояснення (необов’язково)',
  reportDetailsLong: (max: number) => `Пояснення має бути не довше за ${max} символів`,
  reportHint: 'Скаргу розгляне модератор. Автор не дізнається, хто її надіслав.',
  sendReport: 'Надіслати скаргу',
  reportSent: 'Скаргу надіслано. Її розгляне модератор.',
  alreadyReported: 'Ви вже скаржилися на це. Повторна скарга не потрібна.',
  reportGone: 'Цей матеріал уже недоступний.',
  closeReport: 'Закрити',

  // Appeals of authors
  rejectedBecause: (reason: string) => `Причина: ${reason}`,
  appeal: 'Оскаржити рішення',
  appealLabel: 'Чому ви не згодні',
  appealHint: 'Апеляцію можна подати один раз. Рішення модератора буде остаточним.',
  appealRequired: 'Поясніть, чому рішення помилкове',
  appealLong: (max: number) => `Пояснення має бути не довше за ${max} символів`,
  sendAppeal: 'Подати апеляцію',
  appealRefused: 'Апеляцію вже подано, або матеріал змінився. Оновіть сторінку.',
  appealStatuses: {
    open: 'Апеляція чекає на модератора.',
    allowed: 'Апеляцію схвалено.',
    rejected: 'Апеляцію відхилено. Це рішення остаточне, але матеріал можна змінити.',
  },
  yourAppeal: (text: string) => `Ви написали: ${text}`,
  appealAnswer: (text: string) => `Відповідь модератора: ${text}`,
};
