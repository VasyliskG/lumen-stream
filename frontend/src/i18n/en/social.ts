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

  // Reports of viewers
  report: 'Report',
  reportComment: (author) => `Report a comment by ${author}`,
  reportTitles: { video: 'Report the video', comment: 'Report the comment' },
  reportReason: 'What is wrong',
  chooseReason: 'Choose a reason',
  reportReasons: {
    spam: 'Spam or advertising',
    insult: 'Insults or hate speech',
    violence: 'Violence',
    sexual: 'Sexual content',
    dangerous: 'Dangerous acts',
    copyright: 'Material of somebody else',
    other: 'Other',
  },
  reportReasonRequired: 'Choose what is wrong',
  reportDetails: 'Explanation (optional)',
  reportDetailsLong: (max) => `The explanation must have at most ${max} characters`,
  reportHint: 'A moderator will look at it. The author will not learn who has sent the report.',
  sendReport: 'Send report',
  reportSent: 'The report is sent. A moderator will look at it.',
  alreadyReported: 'You have already reported this. There is no need to do it again.',
  reportGone: 'This content is not available any more.',
  closeReport: 'Close',

  // Appeals of authors
  rejectedBecause: (reason) => `Reason: ${reason}`,
  appeal: 'Appeal the decision',
  appealLabel: 'Why you disagree',
  appealHint: 'You can appeal only once. The decision of the moderator will be final.',
  appealRequired: 'Explain why the decision is wrong',
  appealLong: (max) => `The explanation must have at most ${max} characters`,
  sendAppeal: 'Send appeal',
  appealRefused: 'There is already an appeal, or the content has changed. Reload the page.',
  appealStatuses: {
    open: 'The appeal waits for a moderator.',
    allowed: 'The appeal is approved.',
    rejected: 'The appeal is rejected. This decision is final, but you can change the content.',
  },
  yourAppeal: (text) => `You wrote: ${text}`,
  appealAnswer: (text) => `Answer of the moderator: ${text}`,
};
