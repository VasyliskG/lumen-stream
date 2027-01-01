import type { Wrap } from '../messages.ts';
import { count, format } from './format.ts';

export const moderation = {
  noService: 'Сервіс модерації не відповідає. Спробуйте трохи пізніше.',
  sections: 'Розділи модерації',
  queue: 'Черга',
  rulesAndThresholds: 'Правила й пороги',

  // Queue
  refresh: 'Оновити чергу',
  reason: 'Причина',
  allReasons: 'Усі',
  loadingQueue: 'Завантажуємо чергу…',
  emptyWithFilter: 'За цим фільтром нічого не чекає.',
  source: 'Звідки',
  allSources: 'Усе',
  sources: { check: 'Перевірка', report: 'Скарга', appeal: 'Апеляція' },
  noDetails:
    'Сервіс модерації не відповідає, тому результатів перевірки й кадрів може бракувати. Скарги та апеляції можна вирішувати й зараз.',
  empty: 'Черга порожня: усе перевірено.',
  categories: {
    stop_word: 'Заборонені слова',
    max_links: 'Забагато посилань',
    max_length: 'Задовгий текст',
    toxicity: 'Токсичність',
    nsfw: 'Відверте зображення',
    unchecked: 'Не перевірено автоматично',
  },
  parts: {
    title: 'Назва',
    description: 'Опис',
    tags: 'Теги',
    comment: 'Коментар',
    frame: 'Кадри',
    post: 'Текст допису',
    option: 'Варіант відповіді',
    image: 'Зображення',
    audio: 'Звук',
    subtitles: 'Субтитри',
  },
  finding: (part: string, problem: string) => `${part}: ${problem}`,
  foundWord: (word: string) => `заборонене слово «${word}»`,
  foundSimilarWord: (word: string) => `схоже на заборонене слово «${word}»`,
  foundLinks: (links: number, max: number) =>
    `посилань ${format.number(links)}, дозволено ${format.number(max)}`,
  foundCharacters: (characters: number, max: number) =>
    `символів ${format.number(characters)}, дозволено ${format.number(max)}`,
  foundByModel: (category: string, confidence: number) =>
    `${category}, впевненість ${format.percent(confidence)}`,

  causes: {
    rule: 'Правило',
    model: 'Модель',
    unchecked: 'Без перевірки',
    report: 'Скарга',
    appeal: 'Апеляція',
  },
  waitsSince: (ago: string) => `додано ${ago}`,
  toQueue: 'До черги',
  next: 'Наступний',
  nextItem: 'Наступний матеріал',
  keysHint: 'Клавіші: J і K — наступний і попередній, A — схвалити, R — відхилити, F — кадри.',

  // One item of the queue
  untitled: 'Без назви',
  comment: 'Коментар',
  toPost: 'До допису',
  toVideo: 'До відео',
  contentTypes: {
    video: 'Відео',
    channel: 'Канал',
    playlist: 'Плейлист',
    post: 'Допис',
    subtitles: 'Субтитри',
  },
  names: {
    video: (title: string) => `відео «${title}»`,
    channel: (title: string) => `канал «${title}»`,
    playlist: (title: string) => `плейлист «${title}»`,
  },
  commentName: (author: string) => `коментар, автор ${author}`,
  postName: (author: string) => `допис, автор ${author}`,
  subtitlesName: (author: string) => `субтитри, автор ${author}`,
  whyInQueue: 'Чому потрапило в чергу',
  heard: 'Сказано у відео',
  heardHint: 'Текст розпізнано автоматично, він може містити помилки. Послухайте це місце.',
  watchFrom: (time: string) => `Дивитися відео з ${time}`,
  quote: (phrase: string) => `«${phrase}»:`,
  scores: 'Оцінки моделі',
  zones: 'Пороги',
  zoneAllow: (review: number) => `Пропустити: до ${format.number(review)}\u00a0%`,
  zoneReview: (review: number, reject: number) =>
    `До модератора: ${format.number(review)}–${format.number(reject)}\u00a0%`,
  zoneReject: (reject: number) => `Відхилити: від ${format.number(reject)}\u00a0%`,
  frames: 'Кадри',
  framesBlurred: 'Кадри можуть бути неприємними, тому вони розмиті.',
  framesOpen: 'Кадри відкрито.',
  showFrames: 'Показати кадри',
  blurFrames: 'Розмити кадри',
  openFrame: (n: number) => `Відкрити кадр ${n}`,
  previousFrame: 'Попередній кадр',
  nextFrame: 'Наступний кадр',
  frameOf: (n: number, all: number) => `${n} з ${all}`,
  frame: (n: number) => `Кадр ${n}`,
  frameFailed: (n: number) => `Кадр ${n} не завантажився`,
  publish: { check: 'Опублікувати', report: 'Порушень немає', appeal: 'Опублікувати' },
  publishItem: {
    check: (item: string) => `Опублікувати ${item}`,
    report: (item: string) => `Порушень немає: ${item}`,
    appeal: (item: string) => `Опублікувати ${item}`,
  },
  published: {
    check: (item: string) => `Опубліковано: ${item}.`,
    report: (item: string) => `Скарги закрито, порушень немає: ${item}.`,
    appeal: (item: string) => `Апеляцію схвалено, опубліковано: ${item}.`,
  },
  reject: { check: 'Відхилити', report: 'Відхилити', appeal: 'Залишити відхиленим' },
  rejectItem: {
    check: (item: string) => `Відхилити ${item}`,
    report: (item: string) => `Відхилити ${item}`,
    appeal: (item: string) => `Залишити відхиленим ${item}`,
  },
  rejected: {
    check: (item: string) => `Відхилено: ${item}.`,
    report: (item: string) => `Відхилено за скаргами: ${item}.`,
    appeal: (item: string) => `Апеляцію відхилено: ${item}.`,
  },
  alreadyDecided: (item: string) =>
    `Рішення вже ухвалив інший модератор, або автор змінив чи видалив контент. Запис прибрано з черги: ${item}.`,
  reportChanged: (item: string) =>
    `Рішення вже ухвалив інший модератор, або автор змінив матеріал. Оновіть чергу, щоб побачити нову версію: ${item}.`,
  otherModerator:
    'Рішення має ухвалити інший модератор: ви автор цього матеріалу або вже його відхилили.',
  notDecided: 'Сервіс модерації не відповідає, рішення не застосовано. Спробуйте ще раз.',
  rejectReason: 'Причина відхилення',
  rejectReasonHint: 'Цей текст побачить автор',
  rejectReasonRequired: 'Напишіть, що порушено',
  rejectReasonLong: (max: number) => `Причина має бути не довша за ${max} символів`,

  // Reports and appeals
  reportedBy: (n: number) =>
    `Скарги від ${count(n, { one: 'людини', few: 'людей', many: 'людей' })}`,
  reportReasons: 'Причини скарг',
  reasonCount: (reason: string, people: number) => `${reason}: ${format.number(people)}`,
  reportDetails: 'Пояснення глядачів',
  changedAfterReports: 'Після цих скарг автор змінив матеріал. Перевірте, чи порушення лишилося.',
  appealText: 'Що пише автор',
  appealAnswer: 'Відповідь автору',
  rejectedByPerson: 'Відхилив модератор, причина',
  rejectedAutomatically: 'Відхилила автоматична перевірка, причина',

  // Statistics
  stats: 'Статистика',
  period: 'Період',
  days: (n: number) => count(n, { one: 'день', few: 'дні', many: 'днів' }),
  loadingStats: 'Завантажуємо статистику…',
  automaticCheck: 'Автоматична перевірка',
  allowedCount: 'Дозволено',
  rejectedCount: 'Відхилено',
  escalatedCount: 'Передано модератору',
  decisions: 'Рішення модераторів',
  confirmedCount: 'Підозра підтвердилася, відхилено',
  dismissedCount: 'Підозра не підтвердилася, опубліковано',
  reportDecisions: 'Скарги глядачів',
  reportsConfirmed: 'Порушення є, відхилено',
  reportsDismissed: 'Порушень немає',
  appealDecisions: 'Апеляції авторів',
  appealsApproved: 'Схвалено, опубліковано',
  appealsRejected: 'Апеляцію відхилено',
  reasons: 'Причини',

  // Rules
  rulesTitle: 'Правила модерації',
  rulesLead: 'Зміни діють для наступних перевірок. Уже опубліковане повторно не перевіряється.',
  textRules: 'Правила для текстів',
  textRulesLead:
    'Перевіряють назву, опис і теги відео, назву й опис каналу, назви публічних плейлистів і коментарі. Діє найсуворіше з тих, що спрацювали.',
  loadingRules: 'Завантажуємо правила…',
  noRules: 'Правил ще немає.',
  noRulesFound: 'Таких правил немає.',
  findRule: 'Знайти правило',
  allKinds: 'Усі',
  rule: 'Правило',
  state: 'Стан',
  stateOn: 'Увімкнено',
  stateOff: 'Вимкнено',
  kind: 'Вид правила',
  kinds: {
    stop_word: {
      title: 'Стоп-слова',
      about:
        'Спрацьовує, коли в тексті є це слово або фраза цілком. Великі літери й повтори літер не заважають, а інші форми слова — окремі правила: «казино» не знайде «казиношний».',
      value: 'Слово або фраза',
    },
    max_links: {
      title: 'Кількість посилань',
      about: 'Спрацьовує, коли в одному тексті більше посилань, ніж дозволено.',
      value: 'Скільки посилань дозволено',
    },
    max_length: {
      title: 'Довжина тексту',
      about: 'Спрацьовує, коли один текст довший, ніж дозволено.',
      value: 'Скільки символів дозволено',
    },
  },
  action: 'Що робити з контентом',
  actions: { review: 'На перевірку', reject: 'Відхилити' },
  stopWord: (word: string) => `«${word}»`,
  maxLinks: (max: number) =>
    `Не більше ${count(max, { one: 'посилання', few: 'посилань', many: 'посилань' })}`,
  maxCharacters: (max: number) =>
    `Не більше ${count(max, { one: 'символу', few: 'символів', many: 'символів' })}`,
  ruleFacts: (action: string, isEnabled: boolean) =>
    `${action} · ${isEnabled ? 'увімкнено' : 'вимкнено'}`,
  latinWarning: (action: string) =>
    `Слово латиницею може збігтися зі схожим українським: «cop» і «сор» для перевірки однакові. Краще оберіть дію «${action}».`,
  rangeHint: (min: number, max: number) => `Ціле число від ${min} до ${max}`,
  rangeWrong: (min: number, max: number) => `Вкажіть ціле число від ${min} до ${max}`,
  wordRequired: 'Вкажіть слово: потрібна хоча б одна літера або цифра',
  wordLong: (max: number) => `Слово або фраза має бути не довша за ${max} символів`,
  valueRefused: 'Це значення не підходить, перевірте довжину й символи',
  tooManyRules: (max: number) => `Правил уже ${max}. Видаліть непотрібне, щоб додати нове.`,
  sameRule: 'Таке правило вже є',
  addRule: 'Додати правило',
  newRule: 'Нове правило',
  add: 'Додати',
  ruleAdded: (rule: string) => `Додано: ${rule}.`,
  ruleSaved: (rule: string) => `Збережено: ${rule}.`,
  ruleGone: (rule: string) => `Правило ${rule} вже видалили.`,
  ruleChangedWhileEditing: (rule: string, facts: string) =>
    `Поки ви редагували, правило змінили. Зараз: ${rule}, ${facts}. Збережіть ще раз, щоб замінити його своїм.`,
  ruleChanged: 'Правило тим часом змінили. Перевірте його й спробуйте ще раз.',
  editRule: (rule: string) => `Змінити: ${rule}`,
  enable: 'Увімкнути',
  enableRule: (rule: string) => `Увімкнути: ${rule}`,
  ruleEnabled: (rule: string) => `Увімкнено: ${rule}.`,
  disable: 'Вимкнути',
  disableRule: (rule: string) => `Вимкнути: ${rule}`,
  ruleDisabled: (rule: string) => `Вимкнено: ${rule}.`,
  deleteRule: (rule: string) => `Видалити: ${rule}`,
  ruleDeleted: (rule: string) => `Видалено: ${rule}.`,
  deleteRuleQuestion: (rule: string) => `Видалити правило ${rule}?`,
  deleteRuleText: 'Якщо правило ще може знадобитися, його можна просто вимкнути.',

  // Thresholds
  thresholdsTitle: 'Пороги для категорій',
  thresholdsLead:
    'Автоматичні аналізатори називають категорію порушення й упевненість у ній. Пороги визначають, з якої впевненості контент іде модератору, а з якої відхиляється. На правила для текстів вони не впливають.',
  thresholdsDefault:
    'Категорія, якої тут немає, має типові значення: на перевірку від 50\u00a0%, відхилити від 90\u00a0%.',
  loadingThresholds: 'Завантажуємо пороги…',
  onlyDefaults: 'Для всіх категорій діють типові значення.',
  category: 'Категорія',
  reviewFrom: 'На перевірку від',
  rejectFrom: 'Відхиляти від',
  addCategory: 'Додати категорію',
  removeCategory: 'Прибрати категорію',
  categoryRemoved: 'Категорію прибрано. Збережіть пороги, щоб зміна подіяла.',
  saveThresholds: 'Зберегти пороги',
  thresholdsSaved: 'Пороги збережено.',
  thresholdsChanged: (saved: string, button: Wrap) => (
    <>
      Поки ви редагували, пороги змінили. Зараз збережено: {saved}. Збережіть ще раз, щоб замінити
      їх своїми, або {button('покажіть збережені')}.
    </>
  ),
  threshold: (category: string, review: number, reject: number) =>
    `${category}: ${format.number(review)}\u00a0% / ${format.number(reject)}\u00a0%`,
  noThresholds: 'жодного порога',
  categoryRequired: 'Вкажіть категорію',
  categoryLong: (max: number) => `Не довше за ${max} символів`,
  categoryRepeated: 'Ця категорія вже є',
  reviewAboveReject: 'Не більше за «Відхиляти від»',
  percentWrong: 'Число від 0 до 100',
  thresholdRefused: 'Це значення не підходить',
};
