const quoted = (title: string | null) => (title ? ` «${title}»` : '');

export const notifications = {
  title: 'Сповіщення',
  linkWithUnread: (n: string) => `Сповіщення, непрочитаних: ${n}`,
  loading: 'Завантажуємо сповіщення…',
  empty: 'Тут з’являться новини про ваші відео, дописи, канал, плейлисти, коментарі та підписки.',
  isNew: 'Нове:',
  unavailable: 'Відео недоступне',
  postUnavailable: 'Допис недоступний',
  aboutPosts: 'Повідомляти про нові дописи каналів із моїх підписок',
  aboutPostsHint: 'Сповіщення про нові відео це не змінює.',

  videoPublished: (title: string | null) => `Ваше відео${quoted(title)} опубліковано`,
  videoRejected: (title: string | null) => `Ваше відео${quoted(title)} відхилено`,
  videoFailed: (title: string | null) => `Не вдалося обробити ваше відео${quoted(title)}`,
  commentRejected: (title: string | null) => `Ваш коментар під відео${quoted(title)} відхилено`,
  channelRejected: 'Нову назву або опис вашого каналу відхилено',
  playlistRejected: (title: string | null) =>
    `Назву вашого публічного плейлиста${quoted(title)} відхилено`,
  newPost: (channel: string | null) =>
    `Новий допис на каналі${channel ? quoted(channel) : ' з ваших підписок'}`,
  postRejected: 'Ваш допис відхилено',
  postFailed: 'Не вдалося обробити зображення вашого допису',
  postCommentRejected: 'Ваш коментар під дописом відхилено',
  postComment: (author: string | null) =>
    author ? `${author} коментує ваш допис` : 'Новий коментар під вашим дописом',
  postCommentReply: (author: string | null) =>
    author
      ? `${author} відповідає на ваш коментар під дописом`
      : 'Нова відповідь на ваш коментар під дописом',
  appealAbout: {
    post: () => 'допис',
    postComment: 'коментар під дописом',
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
