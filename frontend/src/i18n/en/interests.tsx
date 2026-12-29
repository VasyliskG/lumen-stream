import type { Messages } from '../messages.ts';

export const interests: Messages['interests'] = {
  title: 'My interests',

  menu: (title) => `Recommendations: ${title}`,
  menuShort: 'More',
  why: 'Why this video',
  similarTo: (title) => `Similar to “${title}”`,
  reasons: {
    item_based: 'The viewers of the videos you liked also like it.',
    content: 'It has topics that interest you.',
    popular: 'Many people watch it now.',
    new: 'It is new, and few people have seen it.',
    link: 'You opened it by a link.',
  },
  itemBasedOn: (title) => `The viewers of “${title}” also like it.`,
  contentOn: (title) => `It has the same topics as “${title}”.`,
  hideVideo: 'Not interested',
  hideChannel: 'Do not recommend the channel',
  subscribedQuestion: (channel) => `Stop recommending “${channel}”?`,
  subscribedText:
    'You are subscribed to this channel, and the subscription stays. Its videos disappear only from the recommendations. You will still find them on the page of the channel and in the search.',

  videoHidden: 'The video is hidden. There will be fewer similar ones.',
  channelHidden: (channel) => `We no longer recommend the channel “${channel}”.`,
  undo: 'Undo',

  topics: 'Chosen topics',
  topicsSaved: 'The topics are saved.',
  hiddenVideos: 'Hidden videos',
  noHiddenVideos: 'Videos that you mark as “Not interested” appear here.',
  hiddenChannels: 'Hidden channels',
  noHiddenChannels: 'Channels that you ask not to recommend appear here.',
  loading: 'Loading the list…',
  bring: 'Bring back',
  bringBack: (name) => `Bring back “${name}” to the recommendations`,
  reset: 'Start from a clean slate',
  resetLead: 'If the recommendations no longer match your interests, start them again.',
  resetQuestion: 'Start the recommendations from a clean slate?',
  resetText:
    'The recommendations will forget everything you have watched, liked and added to playlists so far. You cannot undo this. The history, likes, playlists, subscriptions, chosen topics and everything hidden stay.',
  resetConfirm: 'Start again',
  resetDone: (link) => <>Done. {link('See the new recommendations')}.</>,
};
