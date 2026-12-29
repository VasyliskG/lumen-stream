import type { Messages } from '../messages.ts';
import { format } from './format.ts';

export const shorts: Messages['shorts'] = {
  title: 'Shorts',
  next: 'Next video',
  previous: 'Previous video',
  comments: (n) => `Comments · ${format.number(n)}`,
  closeComments: 'Close the comments',
  link: 'Link',
  linkCopied: 'The link is copied.',
  linkNotCopied: 'Could not copy the link. Copy the address of the page.',
  empty: (link) => <>There are no new short videos yet. {link('See the catalog')}.</>,
  end: (link) => <>These are all short videos. Other videos are {link('in the catalog')}.</>,
  emptyChannel: 'The channel has no short videos yet.',
};
