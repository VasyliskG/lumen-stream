import type { Messages } from '../messages.ts';

export const studio: Messages['studio'] = {
  myVideos: 'My videos',
  channel: 'Channel',
  addVideo: 'Add video',
  status: 'Status',
  allStatuses: 'All',
  loadingList: 'Loading the list…',
  noneWithStatus: 'There are no videos with this status.',
  empty:
    'Your videos will appear here. Add the first one: MP4, MOV, WebM or MKV up to 500 MB and 15 minutes.',
  created: (date) => `Created ${date}`,
  toList: 'Back to the videos',

  statuses: {
    awaiting_upload: 'File not uploaded',
    uploaded: 'Waiting for processing',
    processing: 'Processing',
    failed: 'Processing failed',
    moderation: 'In review',
    review: 'A moderator is checking',
    published: 'Published',
    rejected: 'Rejected',
  },
  uploading: 'Uploading the file',
  failures: {
    not_a_video: 'The file has no video or is damaged. Upload another file.',
    too_long: 'The video is longer than 15 minutes. Shorten it and upload it again.',
    unsupported_resolution: 'This resolution is not supported. Upload another file.',
    processing_failed: 'Something went wrong during processing. Upload the file again.',
  },

  // Upload
  newVideo: 'New video',
  upload: 'Upload',
  file: 'File',
  otherFile: 'Another file',
  uploadFile: 'Upload file',
  fileHint: 'MP4, MOV, WebM or MKV up to 500 MB and 15 minutes',
  fileDropHint: 'MP4, MOV, WebM or MKV up to 500 MB and 15 minutes. You can drop the file here.',
  rights: 'I have the rights to this video, or it has a free licence',
  rightsRequired: 'Confirm the rights: the video cannot be uploaded without this',
  fileRequired: 'Choose a video file',
  fileType: 'Only MP4, MOV, WebM and MKV files can be used',
  fileLarge: 'The file is too large: 500 MB at most',
  uploadOf: (name) => `Upload of the file ${name}`,
  uploadedPart: (sent, total) => `${sent} of ${total}`,
  checkingFile: 'Checking the file…',
  storageRefused: 'The storage did not accept the file. Try to upload it again.',
  alreadyUploaded: 'This video already has a file. Reload the page.',

  // Fields of a video and of a channel
  title: 'Title',
  description: 'Description',
  category: 'Category',
  chooseCategory: 'Choose from the list',
  tagsHint: 'Separated by commas, for example: travel, mountains',
  tooLong: (max) => `At most ${max} characters`,
  videoTitleRequired: 'Enter the video title',
  titleRefused: 'This title cannot be used, change it',
  descriptionLong: (max) => `The description is too long: use at most ${max} characters`,
  descriptionRefused: 'This description cannot be used, change it',
  categoryRequired: 'Choose a category',
  categoryRefused: 'This category no longer exists, choose another one',
  tooManyTags: (max) => `At most ${max} tags`,
  tagLong: (max) => `A tag is too long: use at most ${max} characters`,
  tagsRefused: 'These tags cannot be used, change them',

  // One video
  watch: 'Watch',
  checkedAgain:
    'If you change the title, description or tags, the video will be reviewed again. Until then only you can see it.',
  deleteVideo: 'Delete video',
  deleteQuestion: (title) => `Delete “${title}”?`,
  deleteText: 'The video and its files will be deleted. This cannot be undone.',

  // Channel
  yourChannel: 'Your channel',
  loadingChannel: 'Loading the channel…',
  newChannel: 'Create a channel',
  newChannelLead: 'A channel is your page with videos. You need it to add them.',
  createChannel: 'Create channel',
  channelTitle: 'Channel title',
  channelTitleRequired: 'Enter the channel title',
  handle: 'Channel address',
  handleHint: 'A short name in Latin letters, for example karpaty-travel',
  handleWrong: 'From 3 to 30 characters: small Latin letters, digits, “_” and “-”',
  handleTaken: 'This address is already taken, choose another one',
  handleRefused: 'This address cannot be used, change it',
  oldNameShown:
    'Until the new title and description are approved, others see the previous ones or, if there were none, only the address of the channel.',
  hasChannel: 'You already have a channel. Reload the page.',
};
