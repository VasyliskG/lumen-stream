import { format } from './format.ts';

export const playlists = {
  loadingAll: 'Завантажуємо плейлисти…',
  none: 'У вас ще немає плейлистів.',
  create: 'Створити плейлист',
  createShort: 'Створити',
  new: 'Новий плейлист',
  title: 'Назва плейлиста',
  isPublic: 'Публічний: його відкриє кожен, хто має посилання',
  hiddenUntilChecked: 'Інші відкриють плейлист, коли його назву схвалять.',
  titleRequired: 'Вкажіть назву',
  titleLong: (max: number) => `Назва має бути не довша за ${max} символів`,
  titleRefused: 'Ця назва не підходить, перевірте довжину й символи',
  tooMany: 'У вас уже 200 плейлистів. Видаліть непотрібний, щоб створити новий.',
  facts: (isPublic: boolean, videos: number) =>
    `${isPublic ? 'Публічний' : 'Приватний'} · ${format.number(videos)} відео`,
  editOne: (title: string) => `Змінити «${title}»`,
  deleteOne: (title: string) => `Видалити «${title}»`,
  deleteQuestion: (title: string) => `Видалити «${title}»?`,
  deleteText: 'Самі відео залишаться, а плейлист повернути не можна.',

  add: 'Додати до плейлиста',
  close: 'Закрити',
  createAndAdd: 'Створити й додати',
  notAdded: (title: string) =>
    `Плейлист «${title}» створено, але відео не додано. Позначте його у списку.`,
  full: 'У цьому плейлисті вже 500 відео, більше додати не можна.',

  playlist: 'Плейлист',
  loadingOne: 'Завантажуємо плейлист…',
  mine: 'Мої плейлисти',
  empty: 'Тут ще немає відео.',
  emptyOwn: 'Тут ще немає відео. Відкрийте відео й натисніть «Додати до плейлиста».',
  drag: 'Перетягніть, щоб змінити порядок',
  up: 'Вище',
  moveUp: (title: string) => `Вище: «${title}»`,
  down: 'Нижче',
  moveDown: (title: string) => `Нижче: «${title}»`,
  removeVideo: (title: string) => `Прибрати «${title}» з плейлиста`,
  place: (place: number, total: number) =>
    `Місце ${format.number(place)} з ${format.number(total)}`,
  changed: 'Список відео тим часом змінився. Перевірте його й спробуйте ще раз.',
};
