import type { Wrap } from '../messages.ts';
import { count } from './format.ts';

export const common = {
  languageFailed: 'Не вдалося змінити мову. Перевірте інтернет і оновіть сторінку.',

  // Header
  toHome: 'lumen-stream, на головну',
  account: 'Акаунт',
  signIn: 'Увійти',
  createAccount: 'Створити акаунт',
  subscriptions: 'Підписки',
  history: 'Історія',
  playlists: 'Плейлисти',
  studio: 'Студія',
  moderation: 'Модерація',
  admin: 'Адміністрування',
  signOut: 'Вийти',
  menu: (name: string) => `Меню: ${name}`,

  // Buttons
  save: 'Зберегти',
  saveChanges: 'Зберегти зміни',
  saved: 'Збережено',
  cancel: 'Скасувати',
  edit: 'Змінити',
  remove: 'Прибрати',
  delete: 'Видалити',
  keep: 'Залишити',
  showMore: 'Показати ще',
  tryAgain: 'Спробувати ще раз',
  wait: 'Зачекайте…',
  showPassword: 'Показати пароль',
  hidePassword: 'Сховати пароль',
  show: 'Показати',
  hide: 'Сховати',

  // Videos
  video: 'Відео',
  loadingVideo: 'Завантажуємо відео…',
  loadingVideos: 'Завантажуємо відео…',
  tags: 'Теги',
  views: (n: number) => count(n, { one: 'перегляд', few: 'перегляди', many: 'переглядів' }),

  // Errors
  offline: 'Немає зв’язку із сервером. Перевірте інтернет і спробуйте ще раз.',
  tooManyAttempts: (minutes: number) =>
    `Забагато спроб. Спробуйте через ${count(minutes, { one: 'хвилину', few: 'хвилини', many: 'хвилин' })}.`,
  sessionExpired: 'Сеанс завершився. Увійдіть ще раз.',
  serverDown: 'Сервер тимчасово не працює. Спробуйте трохи пізніше.',
  actionFailed: 'Не вдалося виконати дію. Оновіть сторінку і спробуйте ще раз.',

  // Error pages
  notFoundTitle: 'Сторінку не знайдено',
  notFoundHeading: 'Такої сторінки немає',
  notFoundText: (link: Wrap) => <>Можливо, в адресі помилка. {link('Перейдіть на головну')}.</>,
  errorTitle: 'Помилка',
  errorHeading: 'Сторінка не відкрилася',
  reload: 'Оновити сторінку',
};
