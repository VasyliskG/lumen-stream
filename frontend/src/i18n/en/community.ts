import type { Messages } from '../messages.ts';
import { count, format } from './format.ts';

export const community: Messages['community'] = {
  title: 'Community',
  post: 'Post',
  postOf: (channel) => `Post by ${channel}`,
  allPosts: 'All posts of the channel',
  loading: 'Loading posts…',
  loadingOne: 'Loading the post…',
  empty: 'Posts of the channels you follow will appear here.',
  emptyChannel: 'The channel has no posts yet.',
  emptyOwn: 'You have not written anything yet. Tell your viewers what you are working on.',

  // One post
  edited: 'edited',
  pinned: 'Pinned',
  comments: (n) => `Comments · ${format.number(n)}`,
  report: (channel) => `Report a post by ${channel}`,
  pin: 'Pin',
  unpin: 'Unpin',
  deleteQuestion: 'Delete the post?',
  deleteText: 'Its images, comments and votes will be deleted too. They cannot be restored.',
  statuses: {
    processing: 'Processing the images',
    failed: 'Could not be processed',
    moderation: 'In review',
    review: 'A moderator is checking',
    published: 'Published',
    rejected: 'Rejected',
  },
  failed: 'One of the images is damaged or too large. Edit the post and add another one.',
  oldShown: 'For now viewers see the previous version.',

  // Images
  images: 'Images',
  image: (n, all) => `Image ${n} of ${all}`,
  openImage: (n, all) => `Open image ${n} of ${all}`,
  imageWaits: 'The image is still being processed',
  previousImage: 'Previous',
  nextImage: 'Next',

  // Polls
  poll: 'Poll',
  votes: (n) => count(n, { one: 'vote', other: 'votes' }),
  ownVote: 'your vote',
  voteHint: 'You will see the results after you vote. A vote cannot be changed.',

  // The form
  newPost: 'New post',
  confirmToPost: 'To write posts, confirm your email.',
  body: 'Text of the post',
  question: 'Question',
  publish: 'Publish',
  sent: 'The post is sent for a check. Viewers will see it after that.',
  addImages: 'Add images',
  removeImage: (n) => `Remove image ${n}`,
  sendingImage: (n) => `Sending image ${n}`,
  addVideo: 'Attach a video',
  chooseVideo: 'Choose your video',
  noVideos: 'You have no published videos yet.',
  removeVideo: 'Remove the video',
  addPoll: 'Create a poll',
  removePoll: 'Remove the poll',
  options: 'Answers',
  option: (n) => `Answer ${n}`,
  addOption: 'Add an answer',
  removeOption: (n) => `Remove answer ${n}`,
  optionsFrozen: 'The answers of a published poll cannot be changed.',

  // Mistakes
  bodyRequired: 'Write the text of the post',
  bodyLong: (max) => `The text must have at most ${format.number(max)} characters`,
  bodyRefused: 'This text cannot be used, check its length',
  optionsFew: (min) => `Fill in at least ${min} answers`,
  optionsSame: 'The answers must be different',
  optionLong: (max) => `An answer must have at most ${max} characters`,
  imageType: 'Only JPEG, PNG and WebP images can be used.',
  imageLarge: 'An image must be at most 10 MB.',
  tooManyImages: (max) => `A post can have at most ${max} images.`,
  imagesFailed: 'Some images were not sent. Remove them or add them again.',
  imageGone: 'An image was not saved. Remove it and add it again.',
  videoGone: 'This video is not available any more. Choose another one.',
  pollPublished:
    'The poll is already published, so its answers cannot be changed. Reload the page.',
  postGone: 'This post is already deleted.',
  dayLimit: (max, hours) =>
    `You can publish up to ${max} posts a day. Try again in ${count(hours, { one: 'hour', other: 'hours' })}.`,
};
