import type { Messages } from '../messages.ts';
import { count, format } from './format.ts';

export const social: Messages['social'] = {
  likes: (n) => `Like · ${format.number(n)}`,
  subscribe: 'Subscribe',
  subscribed: 'Subscribed',

  loadingSubscriptions: 'Loading subscriptions…',
  noSubscriptions: 'You have not subscribed to any channel yet.',

  comments: 'Comments',
  send: 'Comment',
  yourComment: 'Your comment',
  writeComment: 'Write a comment',
  loadingComments: 'Loading comments…',
  noComments: 'There are no comments yet.',
  showNew: (n) => `Show ${count(n, { one: 'new comment', other: 'new comments' })}`,
  rejected: 'Rejected',
  inReview: 'In review',
  edit: 'Edit',
  editComment: 'Edit comment',
  commentRequired: 'Write a comment',
  commentLong: (max) => `The comment must have at most ${max} characters`,
  commentRefused: 'This comment cannot be used, check the length of the text',
};
