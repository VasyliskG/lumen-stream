import type { Messages } from '../messages.ts';

const quoted = (title: string | null) => (title ? ` “${title}”` : '');

export const notifications: Messages['notifications'] = {
  title: 'Notifications',
  linkWithUnread: (n) => `Notifications, unread: ${n}`,
  loading: 'Loading notifications…',
  empty:
    'News about your videos, posts, channel, playlists, comments and subscriptions will appear here.',
  isNew: 'New:',
  unavailable: 'The video is not available',
  postUnavailable: 'The post is not available',
  aboutPosts: 'Tell me about new posts of the channels I follow',
  aboutPostsHint: 'This does not change the news about new videos.',

  videoPublished: (title) => `Your video${quoted(title)} is published`,
  videoRejected: (title) => `Your video${quoted(title)} is rejected`,
  videoFailed: (title) => `Your video${quoted(title)} could not be processed`,
  commentRejected: (title) => `Your comment on the video${quoted(title)} is rejected`,
  channelRejected: 'The new title or description of your channel is rejected',
  playlistRejected: (title) => `The title of your public playlist${quoted(title)} is rejected`,
  newPost: (channel) =>
    `New post on ${channel ? `the channel${quoted(channel)}` : 'a channel you follow'}`,
  postRejected: 'Your post is rejected',
  postFailed: 'The images of your post could not be processed',
  postCommentRejected: 'Your comment on a post is rejected',
  postComment: (author) =>
    author ? `${author} commented on your post` : 'New comment on your post',
  postCommentReply: (author) =>
    author ? `${author} replied to your comment on a post` : 'New reply to your comment on a post',
  appealAbout: {
    post: () => 'your post',
    postComment: 'your comment on a post',
    video: (title) => `the video${quoted(title)}`,
    comment: (title) => `your comment on the video${quoted(title)}`,
    channel: () => 'the title or description of your channel',
    playlist: (title) => `the title of the playlist${quoted(title)}`,
  },
  appealApproved: (about) => `Your appeal about ${about} is approved`,
  appealRejected: (about) => `Your appeal about ${about} is rejected`,
  newVideo: (title, channel) =>
    `New video${quoted(title)} on ${channel ? `the channel${quoted(channel)}` : 'a channel you follow'}`,
  newComment: (title, author) =>
    author
      ? `${author} commented on your video${quoted(title)}`
      : `New comment on your video${quoted(title)}`,
  commentReply: (title, author) =>
    author
      ? `${author} replied to your comment on the video${quoted(title)}`
      : `New reply to your comment on the video${quoted(title)}`,
};
