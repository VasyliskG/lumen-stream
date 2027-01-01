import { count } from './format.ts';
import type { Messages } from '../messages.ts';

export const studio: Messages['studio'] = {
  myVideos: 'My videos',
  channel: 'Channel',
  addVideo: 'Add video',
  short: 'Short',
  status: 'Status',
  allStatuses: 'All',
  loadingList: 'Loading the list…',
  noneWithStatus: 'There are no videos with this status.',
  empty:
    'Your videos will appear here. Add the first one: MP4, MOV, WebM or MKV up to 500 MB and 15 minutes.',
  continue: 'Continue',
  continueDraft: (title) => `Continue “${title}”`,
  deleteOne: (title) => `Delete “${title}”`,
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
  path: 'The way of the video',
  steps: {
    upload: 'Upload',
    processing: 'Processing',
    check: 'Review',
    publication: 'Publication',
  },
  waiting: {
    draft: 'The previous upload was interrupted. Choose the file again and check the description.',
    file: 'Choose a file: it will be uploaded while you fill in the description.',
    fileAndForm:
      'The file is being uploaded. Fill in the description meanwhile. Do not close this page, or you will have to start again.',
    form: 'The file is on the server. Fill in the description and press “Send for processing” to start the processing.',
    processing:
      'The server prepares the video. You can close the tab, the status will change by itself.',
    check:
      'We check that the video follows the rules. You can close the tab, the status will change by itself.',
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
  sendVideo: 'Send for processing',
  file: 'File',
  otherFile: 'Another file',
  uploadFile: 'Upload file',
  fileHint: 'MP4, MOV, WebM or MKV up to 500 MB and 15 minutes',
  fileDropHint: 'MP4, MOV, WebM or MKV up to 500 MB and 15 minutes. You can drop the file here.',
  rights: 'I have the rights to this video, or it has a free licence',
  rightsRequired: 'Confirm the rights: the video cannot be sent without this',
  fileRequired: 'Choose a video file',
  fileType: 'Only MP4, MOV, WebM and MKV files can be used',
  fileLarge: 'The file is too large: 500 MB at most',
  uploadOf: (name) => `Upload of the file ${name}`,
  uploadedPart: (sent, total) => `${sent} of ${total}`,
  checkingFile: 'Checking the file…',
  fileSent: 'The file is uploaded',
  keepTab:
    'Do not close the tab while the file is being uploaded. You can open other pages of the site.',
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
  watchVideo: (title) => `Watch “${title}”`,
  editing: 'Editing',
  preview: 'How others will see it',
  noTitle: 'No title',
  checkedAgain:
    'If you change the title, description or tags, the video will be reviewed again. Until then only you can see it.',
  deleteVideo: 'Delete video',
  deleteQuestion: (title) => `Delete “${title}”?`,
  deleteText: 'The video and its files will be deleted. This cannot be undone.',

  // Subtitles
  subtitles: {
    title: 'Subtitles',
    ofVideo: (title) => `Subtitles: ${title}`,
    loading: 'Loading the subtitles…',
    missing:
      'There are no subtitles yet. They appear when the check recognizes speech in the video. A video without sound will not have them.',
    noSpeech: 'No words are heard in this video, so it has no subtitles.',
    show: 'Show the subtitles to viewers',
    hint: 'Press a time to hear that place. A corrected text is checked first, and until then viewers see the previous one. An empty line is not shown.',
    video: 'Video for checking the subtitles',
    playFrom: (time) => `Play from ${time}`,
    lineAt: (time) => `Text at ${time}`,
    nowShown: (text) => `Viewers still see: ${text}`,
    nowHidden: 'Viewers do not see this line yet',
    removed: 'This line is not shown',
    long: (max) => `Make it shorter: the screen has two rows of ${max} characters`,
    unsaved: (n) => `Not saved: ${count(n, { one: 'line', other: 'lines' })}`,
    sent: 'Saved, the text is being checked',
    changed:
      'The subtitles have changed in another tab or after a new recognition. Look at your corrections and save them again.',
  },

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

  // Statistics
  stats: {
    title: 'Statistics',
    ofVideo: (title) => `Statistics: ${title}`,
    loading: 'Counting views…',
    period: 'Period',
    days: (n) => count(n, { one: 'day', other: 'days' }),
    empty:
      'No views yet. Numbers and charts will appear here when signed-in viewers start watching.',
    views: 'Views',
    viewers: 'Different viewers',
    watched: 'Minutes watched',
    newSubscribers: 'New subscribers',
    averageShare: 'Watched on average',
    likes: 'Likes',
    comments: 'Comments',
    before: (value) => `before: ${value}`,
    fewViewers: 'Shown from 5 viewers',

    asTable: 'Show as a table',
    date: 'Date',
    dayViews: (date, views) => `${date}: ${views}`,

    topVideos: 'Most popular videos of the period',
    noViews: 'There were no views in this period.',

    retention: 'Audience retention',
    retentionLead:
      'The share of views that reached each moment of the video. Click a point of the chart or a time in the table to open that place.',
    retentionFew:
      'The curve will appear when at least 5 different viewers besides you watch the video in the period. With fewer, it would show what one person did.',
    retentionSummary: (end) => `Retention line. ${end} of views reached the end.`,
    moment: 'Moment',
    reached: 'Reached',
    retentionRules: [
      'Other videos of the channel are of the same kind, ordinary or short. Their length differs, so the same part of a video is compared.',
      'The player reports its position every 10 seconds, so there is no finer curve, and an interrupted view can lose up to 10 seconds.',
      'If a viewer jumps forward, the skipped part counts as reached: the curve shows where people leave. The minutes and the average share do not include skipped parts.',
      'Going back and repeating do not change the curve.',
      'If a viewer returns to the video within a day, this continues the same view.',
    ],

    howCounted: 'How this is counted',
    allTimeChannel: (views) =>
      `For all time: ${views}. This is the sum of the numbers under all videos of the channel, without deleted videos.`,
    allTimeVideo: (views) => `For all time: ${views}. This is the same number as under the video.`,
    signedInOnly:
      'Only signed-in viewers are counted. Views of guests are recorded neither here nor in the number under a video.',
    viewRule:
      'A view counts after 10 seconds or at the end of the video, at most once a day for one viewer.',
    historyRule: 'If viewers clear their history, their views stay here.',
    dayRule: (zone) =>
      `A day starts at midnight in the time zone ${zone}. Today is not over, so the previous period ends at the same time of the day.`,
    subscriberRule:
      'New subscribers are those who subscribed in the period and are still subscribed.',
    privacyRule:
      'Nobody sees who has watched. Minutes, the average share and retention are shown only for at least 5 viewers besides you.',

    about: {
      views: 'How many times people watched for 10 seconds or to the end.',
      viewers: 'How many different people watched.',
      watched: 'The time that viewers really watched, without skipped parts.',
      newSubscribers: 'Subscribed in the period and are still subscribed.',
      averageShare: 'The part of the video that a viewer sees in one view.',
      likes: 'Likes of the period that were not taken back.',
      comments: 'Published comments of the period.',
      newViewers: 'Had watched no video of the channel before this period.',
      returningViewers: 'Had watched the channel before this period too.',
      subscriberShare: 'The share of views from people who were subscribed at that moment.',
      joined: 'All subscriptions of the period, even if the person left later.',
      left: 'How many times a subscription was cancelled.',
      net: 'Joined minus left.',
      firstDay: 'Views in the 24 hours after the publication.',
      firstWeek: 'Views in the 7 days after the publication.',
    },

    allTime: 'All time',
    ownPeriod: 'Own period',
    from: 'From',
    to: 'To',
    show: 'Show',

    byStep: { day: 'Views by day', week: 'Views by week', month: 'Views by month' },
    byDayAbout: 'When people watched more and when less.',
    barsSummary: (title, total, most) =>
      `${title}, bars. ${total} in total, at most ${most} in one.`,
    fewInGroup: 'fewer than 5 viewers',
    few: 'few viewers',
    fewMark:
      'Striped bars are groups with too few viewers to show the number without telling about a person.',
    allFew: 'There are too few viewers to show the numbers without telling about a person.',
    csv: 'Download CSV',
    csvOf: (name) => `Download CSV: ${name}`,
    inSeconds: (name) => `${name}, s`,

    sources: 'Where viewers came from',
    sourcesAbout: 'The place where a viewer clicked on the video.',
    source: 'Source',
    sourceNames: {
      home: 'Home page',
      similar: 'Similar videos',
      shorts: 'Feed of short videos',
      search: 'Search',
      subscriptions: 'New video notifications to subscribers',
      channel: 'Channel page',
      playlist: 'Playlist',
      external: 'External or direct link',
      other: 'Other pages of the site',
      unknown: 'Unknown',
    },
    sourceRule:
      'The source is recorded since the day this section appeared. Older views and views from the mobile app have the source “Unknown”.',

    audience: 'Viewers',
    audienceAbout: 'Whether new people come and whether those who have watched return.',
    newViewers: 'New viewers',
    returningViewers: 'Returned',
    subscriberShare: 'Views from subscribers',

    subscribers: 'Subscribers',
    subscribersAbout: 'How the number of subscribers changed in the period.',
    joined: 'Joined',
    left: 'Left',
    net: 'Net change',
    leftUnknown: 'Not recorded then',
    leftFrom: (date) =>
      `Cancelled subscriptions are counted since ${date}. Nobody knows who left before, so for the older days the net change is higher than it really was.`,

    byWeekday: 'Days of the week',
    byWeekdayAbout: 'On which days the channel is watched most.',
    weekday: 'Day of the week',
    byHour: 'Hours',
    byHourAbout: 'At what time people start to watch, in your time zone.',
    hour: 'Hour',

    formats: 'Ordinary and short videos',
    formatsAbout: 'Short videos are watched in another way, so their numbers stand apart.',
    regular: 'Ordinary',
    shorts: 'Short',
    short: 'Short',
    formatColumns: {
      format: 'Kind',
      views: 'Views',
      minutes: 'Minutes',
      averageTime: 'Average time',
      averageShare: 'Average share',
      finished: 'Finished',
    },

    allVideos: 'All videos',
    allVideosAbout:
      'Numbers of the chosen period. “Subscriptions” are people who subscribed within a day after watching this video.',
    videoColumns: {
      views: 'Views',
      averageTime: 'Average time',
      finished: 'Finished',
      likes: 'Likes',
      comments: 'Comments',
      subscribed: 'Subscriptions',
      published: 'Published',
    },
    sort: 'Sort by',
    ascending: 'Smallest first',
    descending: 'Largest first',

    firstViews: 'First days after the publication',
    firstViewsAbout:
      'Does not depend on the chosen period. Compared with the previous videos of the same kind, 10 at most, at the same age.',
    firstDay: 'First 24 hours',
    firstWeek: 'First 7 days',
    usually: (views, videos) =>
      `usually ${views} (${count(videos, { one: 'video', other: 'videos' })})`,
    nothingBefore: 'nothing to compare with yet',
    stillRunning: 'still running',

    thisVideo: 'This video',
    channelAverage: 'Other videos of the channel',
    channelHas: (share) => `other videos ${share}`,

    searches: 'What people searched for',
    searchesAbout: 'Searches that at least 5 different people typed.',
    query: 'Search',
    noSearches:
      'There are no such searches in this period. Rare ones are not shown, because they could tell about a person.',
    groupRule:
      'Groups with fewer than 5 viewers besides you are hidden. Sometimes a neighbouring group is hidden too, so the number cannot be found by subtraction.',
  },
};
