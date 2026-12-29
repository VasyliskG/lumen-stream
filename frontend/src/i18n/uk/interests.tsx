import type { Wrap } from '../messages.ts';

export const interests = {
  title: 'Мої інтереси',

  // The menu of a recommended video
  menu: (title: string) => `Рекомендації: ${title}`,
  menuShort: 'Ще',
  why: 'Чому це відео',
  similarTo: (title: string) => `Схоже на «${title}»`,
  reasons: {
    item_based: 'Воно подобається тим самим глядачам, що й відео, які сподобалися вам.',
    content: 'У ньому є теми, які вам цікаві.',
    popular: 'Його зараз багато дивляться.',
    new: 'Воно нове, і його ще мало хто бачив.',
    link: 'Ви відкрили його за посиланням.',
  },
  itemBasedOn: (title: string) => `Воно подобається тим самим глядачам, що й «${title}».`,
  contentOn: (title: string) => `У ньому ті самі теми, що й у відео «${title}».`,
  hideVideo: 'Не цікавить',
  hideChannel: 'Не рекомендувати канал',
  subscribedQuestion: (channel: string) => `Не рекомендувати «${channel}»?`,
  subscribedText:
    'Ви підписані на цей канал, і підписка залишиться. Його відео зникнуть лише з рекомендацій, а на сторінці каналу й у пошуку вони будуть, як і раніше.',

  // In place of a hidden video
  videoHidden: 'Відео приховано. Схожих буде менше.',
  channelHidden: (channel: string) => `Канал «${channel}» більше не рекомендуємо.`,
  undo: 'Скасувати',

  // The page
  topics: 'Обрані теми',
  topicsSaved: 'Теми збережено.',
  hiddenVideos: 'Приховані відео',
  noHiddenVideos: 'Тут будуть відео, які ви позначили «Не цікавить».',
  hiddenChannels: 'Приховані канали',
  noHiddenChannels: 'Тут будуть канали, які ви попросили не рекомендувати.',
  loading: 'Завантажуємо список…',
  bring: 'Повернути',
  bringBack: (name: string) => `Повернути «${name}» до рекомендацій`,
  reset: 'Почати з чистого аркуша',
  resetLead: 'Якщо рекомендації більше не схожі на те, що вам цікаво, почніть їх спочатку.',
  resetQuestion: 'Почати рекомендації з чистого аркуша?',
  resetText:
    'Рекомендації забудуть усе, що ви досі дивилися, вподобали й додали до плейлистів. Скасувати це не можна. Історія, вподобання, плейлисти, підписки, обрані теми й приховане залишаться.',
  resetConfirm: 'Почати спочатку',
  resetDone: (link: Wrap) => <>Готово. {link('Подивіться нові рекомендації')}.</>,
};
