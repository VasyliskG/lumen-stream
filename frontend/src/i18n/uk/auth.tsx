import type { Wrap } from '../messages.ts';

export const auth = {
  signInTitle: 'Вхід',
  noAccount: (link: Wrap) => <>Ще немає акаунта? {link('Створіть його')}</>,
  registerTitle: 'Новий акаунт',
  hasAccount: (link: Wrap) => <>Уже маєте акаунт? {link('Увійдіть')}</>,

  email: 'Електронна пошта',
  password: 'Пароль',
  passwordHint: (min: number) => `Щонайменше ${min} символів`,
  name: 'Ім’я',
  nameHint: 'Його бачитимуть інші під вашими коментарями',

  emailRequired: 'Введіть електронну пошту',
  emailWrong: 'Перевірте адресу: вона має виглядати як name@example.com',
  emailTaken: 'Акаунт із цією поштою вже існує. Увійдіть у нього.',
  emailRefused: 'Перевірте адресу електронної пошти',
  passwordRequired: 'Введіть пароль',
  passwordShort: (min: number) => `Пароль закороткий: потрібно щонайменше ${min} символів`,
  passwordLong: (max: number) => `Пароль задовгий: щонайбільше ${max} символів`,
  passwordRefused: 'Цей пароль надто поширений, його легко вгадати. Введіть інший',
  nameLength: (min: number, max: number) => `Ім’я має містити від ${min} до ${max} символів`,
  nameRefused: 'Це ім’я не підходить, введіть інше',
  wrongCredentials: 'Неправильна пошта або пароль.',
  blocked: 'Цей акаунт заблоковано адміністратором.',

  topicsTitle: 'Що вам цікаво?',
  topicsLead: 'Перша стрічка збереться з цих тем. Далі вона підлаштується під те, що ви дивитеся.',
  topicsLimit: (max: number) => `Виберіть до ${max} тем`,
  loadingTopics: 'Завантажуємо теми…',
  saveTopics: 'Зберегти теми',
  skip: 'Пропустити',
};
