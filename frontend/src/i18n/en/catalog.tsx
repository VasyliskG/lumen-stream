import type { Messages } from '../messages.ts';
import { count } from './format.ts';

export const catalog: Messages['catalog'] = {
  feed: 'Recommendations',
  allVideos: 'Catalog',
  sources: {
    item_based: 'Similar to what you liked',
    content: 'From your topics',
    popular: 'Popular',
    new: 'New video',
  },
  feedEmpty: (link) => (
    <>There are no new recommendations yet. {link('See the catalog')} with all videos.</>
  ),
  feedEmptyAuthor:
    'Videos of other authors appear here, and there are no new ones yet. Viewers find your videos in the catalog and on your channel.',
  myChannel: 'My channel',
  chooseTopics: 'Choose topics',
  feedEnd: (link) => <>These are all recommendations. Other videos are {link('in the catalog')}.</>,

  searchLabel: 'Search videos',
  searchButton: 'Search',
  searchHeading: (query) => `Search: ${query}`,
  heading: 'Videos',
  categories: 'Categories',
  allCategories: 'All',
  onlyTag: (tag, link) => (
    <>
      Only with the tag {tag}. {link('Remove the tag')}
    </>
  ),
  nothingFound: (link) => <>Nothing found. Try other words or {link('see all videos')}.</>,
  said: (phrase) => `“${phrase}”`,
  saidAt: (phrase, time) => `Watch from ${time}: “${phrase}”`,
  empty: (link) => <>There are no videos here yet. {link('Add the first one')}.</>,
  order: 'Order',
  sorts: {
    relevance: 'Best match first',
    newest: 'Newest first',
    popular: 'Most popular first',
  },

  channel: 'Channel',
  subscribers: (n) => count(n, { one: 'subscriber', other: 'subscribers' }),
  editChannel: 'Edit channel',
  channelSections: 'Sections of the channel',
  onlyShorts: 'This channel has only short videos, they are on the next tab.',
  emptyChannel: 'The channel has no published videos yet.',
};
