const quoted = (title: string | null) => (title ? ` «${title}»` : '');

export const notifications = {
  title: 'Сповіщення',
  linkWithUnread: (n: string) => `Сповіщення, непрочитаних: ${n}`,
  loading: 'Завантажуємо сповіщення…',
  empty: 'Тут з’являться новини про ваші відео, канал, плейлисти, коментарі та підписки.',
  isNew: 'Нове:',
  unavailable: 'Відео недоступне',

  videoPublished: (title: string | null) => `Ваше відео${quoted(title)} опубліковано`,
  videoRejected: (title: string | null) => `Ваше відео${quoted(title)} відхилено`,
  videoFailed: (title: string | null) => `Не вдалося обробити ваше відео${quoted(title)}`,
  commentRejected: (title: string | null) => `Ваш коментар під відео${quoted(title)} відхилено`,
  channelRejected: 'Нову назву або опис вашого каналу відхилено',
  playlistRejected: (title: string | null) =>
    `Назву вашого публічного плейлиста${quoted(title)} відхилено`,
  appealAbout: {
    video: (title: string | null) => `відео${quoted(title)}`,
    comment: (title: string | null) => `коментар під відео${quoted(title)}`,
    channel: () => 'назву або опис каналу',
    playlist: (title: string | null) => `назву плейлиста${quoted(title)}`,
  },
  appealApproved: (about: string) => `Апеляцію на ${about} схвалено`,
  appealRejected: (about: string) => `Апеляцію на ${about} відхилено`,
  newVideo: (title: string | null, channel: string | null) =>
    `Нове відео${quoted(title)} на каналі${channel ? quoted(channel) : ' з ваших підписок'}`,
  newComment: (title: string | null, author: string | null) =>
    author
      ? `${author} коментує ваше відео${quoted(title)}`
      : `Новий коментар під вашим відео${quoted(title)}`,
  commentReply: (title: string | null, author: string | null) =>
    author
      ? `${author} відповідає на ваш коментар під відео${quoted(title)}`
      : `Нова відповідь на ваш коментар під відео${quoted(title)}`,
};
