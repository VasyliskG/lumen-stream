const quoted = (title: string | null) => (title ? ` «${title}»` : '');

export const notifications = {
  title: 'Сповіщення',
  linkWithUnread: (n: string) => `Сповіщення, непрочитаних: ${n}`,
  loading: 'Завантажуємо сповіщення…',
  empty: 'Тут з’являться новини про ваші відео, коментарі та підписки.',
  isNew: 'Нове:',
  unavailable: 'Відео недоступне',

  videoPublished: (title: string | null) => `Ваше відео${quoted(title)} опубліковано`,
  videoRejected: (title: string | null) => `Ваше відео${quoted(title)} відхилено`,
  videoFailed: (title: string | null) => `Не вдалося обробити ваше відео${quoted(title)}`,
  commentRejected: (title: string | null) => `Ваш коментар під відео${quoted(title)} відхилено`,
  newVideo: (title: string | null, channel: string | null) =>
    `Нове відео${quoted(title)} на каналі${channel ? quoted(channel) : ' з ваших підписок'}`,
  newComment: (title: string | null, author: string | null) =>
    author
      ? `${author} коментує ваше відео${quoted(title)}`
      : `Новий коментар під вашим відео${quoted(title)}`,
};
