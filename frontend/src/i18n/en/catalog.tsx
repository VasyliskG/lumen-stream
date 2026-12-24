import type { Messages } from '../messages.ts';
import { count } from './format.ts';

export const catalog: Messages['catalog'] = {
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
  emptyChannel: 'The channel has no published videos yet.',
};
