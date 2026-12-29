import type { Category } from '../../api/client.ts';
import { count } from './format.ts';

export const common = {
  languageFailed: 'Не вдалося змінити мову. Перевірте інтернет і оновіть сторінку.',

  // Header and sections
  toHome: 'lumen-stream, на головну',
  account: 'Акаунт',
  toContent: 'Перейти до вмісту',
  sections: 'Розділи сайту',
  home: 'Головна',
  foldSections: 'Згорнути',
  settings: 'Мова й тема',
  theme: 'Тема',
  themes: { system: 'Як у системі', light: 'Світла', dark: 'Темна' },
  signIn: 'Увійти',
  createAccount: 'Створити акаунт',
  subscriptions: 'Підписки',
  history: 'Історія',
  playlists: 'Плейлисти',
  workSections: { studio: 'Студія', moderation: 'Модерація', admin: 'Адміністрування' },
  signOut: 'Вийти',
  menu: (name: string) => `Меню: ${name}`,

  // Buttons
  save: 'Зберегти',
  saveChanges: 'Зберегти зміни',
  saved: 'Збережено',
  cancel: 'Скасувати',
  close: 'Закрити',
  actions: 'Дії',
  edit: 'Змінити',
  remove: 'Прибрати',
  delete: 'Видалити',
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
  watchedPart: 'Переглянуто',
  tags: 'Теги',
  views: (n: number) => count(n, { one: 'перегляд', few: 'перегляди', many: 'переглядів' }),

  // Data of the server
  categoryName: ({ name }: Pick<Category, 'name' | 'nameEn'>): string => name,
  reasons: {
    no_violations: 'Порушень не знайдено.',
    reported_before:
      'Попередню версію відхилено через скарги глядачів, тому нову теж має переглянути модератор.',
    video_violation: 'Перевірка знайшла у відео порушення правил платформи.',
    video_title: 'Назва порушує правила платформи. Змініть її, і відео перевірять ще раз.',
    video_description: 'Опис порушує правила платформи. Змініть його, і відео перевірять ще раз.',
    video_tags: 'Теги порушують правила платформи. Змініть їх, і відео перевірять ще раз.',
    video_frames: 'У відео є кадри, які порушують правила платформи.',
    video_not_checked: 'Автоматична перевірка не змогла обробити це відео.',
    comment_violation:
      'Коментар порушує правила платформи. Змініть текст, і коментар перевірять ще раз.',
    comment_not_checked: 'Автоматична перевірка не змогла обробити цей коментар.',
    channel_violation:
      'Назва або опис каналу порушує правила платформи. Змініть їх, і канал перевірять ще раз.',
    channel_title: 'Назва каналу порушує правила платформи. Змініть її, і канал перевірять ще раз.',
    channel_description:
      'Опис каналу порушує правила платформи. Змініть його, і канал перевірять ще раз.',
    channel_not_checked: 'Автоматична перевірка не змогла обробити назву й опис каналу.',
    playlist_title:
      'Назва плейлиста порушує правила платформи. Змініть її, і плейлист перевірять ще раз.',
    playlist_not_checked: 'Автоматична перевірка не змогла обробити назву плейлиста.',
    subtitles_violation:
      'Текст субтитрів порушує правила платформи. Змініть його, і субтитри перевірять ще раз.',
    subtitles_not_checked: 'Автоматична перевірка не змогла обробити текст субтитрів.',
  },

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
  notFoundText: 'Можливо, в адресі помилка або сторінку вже видалили.',
  goHome: 'На головну',
  goToCatalog: 'До каталогу',
  errorTitle: 'Помилка',
  errorHeading: 'Сторінка не відкрилася',
  reload: 'Оновити сторінку',
};
