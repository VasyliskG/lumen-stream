import { messages as site } from '../../../frontend/src/i18n/uk/index.ts';

/** The texts of the site and the ones that only the application needs. */
export const uk = {
  ...site,
  mobile: {
    server: 'Адреса сервера',
    serverHint: 'Адреса сайту, наприклад lumen.example.com',
    serverHintDevelopment: 'Адреса сайту, наприклад http://192.168.0.10:3000',
    serverWrong: 'Перевірте адресу: вона має виглядати як lumen.example.com',
    serverInsecure: 'Ця версія застосунку працює лише із захищеною адресою https://',
    serverUnknown: 'За цією адресою немає lumen-stream. Перевірте її та з’єднання.',
    serverSignsOut: 'Після зміни адреси потрібно буде ввійти ще раз.',
    connect: 'Під’єднатися',
    changeServer: 'Змінити адресу',
    language: 'Мова',
    // Every language is written in itself.
    languages: { uk: 'Українська', en: 'English' },

    actionFailed: 'Не вдалося виконати дію. Спробуйте ще раз.',
    accountCreated: 'Акаунт створено. Увійдіть у нього.',
    goneTitle: 'Відео недоступне',
    goneText: 'Його приховав модератор або видалив автор.',
    playlistGone: 'Цього плейлиста немає або його закрив власник.',
    signInForHistory: 'Увійдіть, щоб бачити історію та продовжувати перегляд з того самого місця.',
    signInForPlaylists: 'Увійдіть, щоб бачити свої плейлисти.',
    guest: 'Ви дивитеся як гість.',
    feedEmpty: 'Нових рекомендацій поки немає. Усі відео є в каталозі.',
    nothingFound: 'Нічого не знайдено. Спробуйте інші слова або іншу категорію.',
    clearSearch: 'Очистити пошук',

    shorts: {
      title: 'Короткі',
      loading: 'Завантажуємо короткі відео…',
      none: 'Коротких відео поки немає.',
      end: 'Це всі короткі відео на зараз.',
      refresh: 'Оновити стрічку',
      comments: (n: number) => `Коментарі · ${site.format.number(n)}`,
      share: 'Поділитися',
      next: 'Наступне відео',
      previous: 'Попереднє відео',
      back: 'Назад',
    },
  },
};
