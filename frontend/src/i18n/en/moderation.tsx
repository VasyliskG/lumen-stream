import type { Messages } from '../messages.ts';
import { count, format } from './format.ts';

export const moderation: Messages['moderation'] = {
  noService: 'The moderation service does not respond. Try again a little later.',
  sections: 'Moderation sections',
  queue: 'Queue',
  rulesAndThresholds: 'Rules and thresholds',

  // Queue
  refresh: 'Refresh queue',
  reason: 'Reason',
  allReasons: 'All',
  loadingQueue: 'Loading the queue…',
  emptyWithFilter: 'Nothing matches this filter.',
  source: 'Source',
  allSources: 'All',
  sources: { check: 'Check', report: 'Report', appeal: 'Appeal' },
  noDetails:
    'The moderation service does not respond, so results of the check and frames may be missing. You can still decide on reports and appeals.',
  empty: 'The queue is empty: everything is checked.',
  categories: {
    stop_word: 'Forbidden words',
    max_links: 'Too many links',
    max_length: 'Text too long',
    toxicity: 'Toxicity',
    nsfw: 'Explicit image',
    unchecked: 'Not checked automatically',
  },
  parts: {
    title: 'Title',
    description: 'Description',
    tags: 'Tags',
    comment: 'Comment',
    frame: 'Frames',
    audio: 'Sound',
    subtitles: 'Subtitles',
  },
  finding: (part, problem) => `${part}: ${problem}`,
  foundWord: (word) => `forbidden word “${word}”`,
  foundSimilarWord: (word) => `sounds like the forbidden word “${word}”`,
  foundLinks: (links, max) => `links: ${format.number(links)}, allowed: ${format.number(max)}`,
  foundCharacters: (characters, max) =>
    `characters: ${format.number(characters)}, allowed: ${format.number(max)}`,
  foundByModel: (category, confidence) => `${category}, confidence ${format.percent(confidence)}`,

  causes: {
    rule: 'Rule',
    model: 'Model',
    unchecked: 'Not checked',
    report: 'Report',
    appeal: 'Appeal',
  },
  waitsSince: (ago) => `added ${ago}`,
  toQueue: 'Back to the queue',
  next: 'Next',
  nextItem: 'Next item',
  keysHint: 'Keys: J and K for the next and the previous, A to approve, R to reject, F for frames.',

  // One item of the queue
  untitled: 'Untitled',
  comment: 'Comment',
  toVideo: 'Go to the video',
  contentTypes: {
    video: 'Video',
    channel: 'Channel',
    playlist: 'Playlist',
    subtitles: 'Subtitles',
  },
  names: {
    video: (title) => `video “${title}”`,
    channel: (title) => `channel “${title}”`,
    playlist: (title) => `playlist “${title}”`,
  },
  commentName: (author) => `comment by ${author}`,
  subtitlesName: (author) => `subtitles by ${author}`,
  whyInQueue: 'Why it is in the queue',
  heard: 'Said in the video',
  heardHint: 'The text was recognized automatically and can have mistakes. Listen to this place.',
  watchFrom: (time) => `Watch the video from ${time}`,
  quote: (phrase) => `“${phrase}”:`,
  scores: 'Scores of the model',
  zones: 'Thresholds',
  zoneAllow: (review) => `Let through: up to ${format.number(review)}%`,
  zoneReview: (review, reject) =>
    `To a moderator: ${format.number(review)}–${format.number(reject)}%`,
  zoneReject: (reject) => `Reject: from ${format.number(reject)}%`,
  frames: 'Frames',
  framesBlurred: 'The frames may be disturbing, so they are blurred.',
  framesOpen: 'The frames are open.',
  showFrames: 'Show frames',
  blurFrames: 'Blur frames',
  openFrame: (n) => `Open frame ${n}`,
  previousFrame: 'Previous frame',
  nextFrame: 'Next frame',
  frameOf: (n, all) => `${n} of ${all}`,
  frame: (n) => `Frame ${n}`,
  frameFailed: (n) => `Frame ${n} did not load`,
  publish: { check: 'Publish', report: 'No violation', appeal: 'Publish' },
  publishItem: {
    check: (item) => `Publish ${item}`,
    report: (item) => `No violation: ${item}`,
    appeal: (item) => `Publish ${item}`,
  },
  published: {
    check: (item) => `Published: ${item}.`,
    report: (item) => `Reports closed, no violation: ${item}.`,
    appeal: (item) => `Appeal approved, published: ${item}.`,
  },
  reject: { check: 'Reject', report: 'Reject', appeal: 'Keep rejected' },
  rejectItem: {
    check: (item) => `Reject ${item}`,
    report: (item) => `Reject ${item}`,
    appeal: (item) => `Keep rejected ${item}`,
  },
  rejected: {
    check: (item) => `Rejected: ${item}.`,
    report: (item) => `Rejected because of reports: ${item}.`,
    appeal: (item) => `Appeal rejected: ${item}.`,
  },
  alreadyDecided: (item) =>
    `Another moderator has already decided, or the author has changed or deleted the content. Removed from the queue: ${item}.`,
  reportChanged: (item) =>
    `Another moderator has already decided, or the author has changed the content. Refresh the queue to see the new version: ${item}.`,
  otherModerator:
    'Another moderator has to decide: you are the author of this content or have already rejected it.',
  notDecided: 'The moderation service does not respond, the decision was not applied. Try again.',
  rejectReason: 'Reason for rejection',
  rejectReasonHint: 'The author will see this text',
  rejectReasonRequired: 'Write what is wrong',
  rejectReasonLong: (max) => `The reason must have at most ${max} characters`,

  // Reports and appeals
  reportedBy: (n) => `Reports from ${count(n, { one: 'person', other: 'people' })}`,
  reportReasons: 'Reasons of the reports',
  reasonCount: (reason, people) => `${reason}: ${format.number(people)}`,
  reportDetails: 'Explanations of viewers',
  changedAfterReports:
    'The author has changed the content after these reports. Check whether the violation is still there.',
  appealText: 'What the author writes',
  appealAnswer: 'Answer to the author',
  rejectedByPerson: 'Rejected by a moderator, the reason',
  rejectedAutomatically: 'Rejected by the automatic check, the reason',

  // Statistics
  stats: 'Statistics',
  period: 'Period',
  days: (n) => count(n, { one: 'day', other: 'days' }),
  loadingStats: 'Loading statistics…',
  automaticCheck: 'Automatic check',
  allowedCount: 'Allowed',
  rejectedCount: 'Rejected',
  escalatedCount: 'Sent to a moderator',
  decisions: 'Decisions of moderators',
  confirmedCount: 'Suspicion confirmed, rejected',
  dismissedCount: 'Suspicion not confirmed, published',
  reportDecisions: 'Reports of viewers',
  reportsConfirmed: 'Violation found, rejected',
  reportsDismissed: 'No violation',
  appealDecisions: 'Appeals of authors',
  appealsApproved: 'Approved, published',
  appealsRejected: 'Appeal rejected',
  reasons: 'Reasons',

  // Rules
  rulesTitle: 'Moderation rules',
  rulesLead: 'Changes work from the next check. Published content is not checked again.',
  textRules: 'Rules for texts',
  textRulesLead:
    'They check the title, description and tags of videos, the title and description of channels, the titles of public playlists, and comments. The strictest rule that matches wins.',
  loadingRules: 'Loading rules…',
  noRules: 'There are no rules yet.',
  noRulesFound: 'There are no such rules.',
  findRule: 'Find a rule',
  allKinds: 'All',
  rule: 'Rule',
  state: 'State',
  stateOn: 'On',
  stateOff: 'Off',
  kind: 'Kind of rule',
  kinds: {
    stop_word: {
      title: 'Stop words',
      about:
        'Works when the text has exactly this word or phrase. Capital and repeated letters do not hide it, but other forms of the word need their own rules: “casino” does not find “casinos”.',
      value: 'Word or phrase',
    },
    max_links: {
      title: 'Number of links',
      about: 'Works when one text has more links than allowed.',
      value: 'How many links are allowed',
    },
    max_length: {
      title: 'Text length',
      about: 'Works when one text is longer than allowed.',
      value: 'How many characters are allowed',
    },
  },
  action: 'What to do with the content',
  actions: { review: 'Send to review', reject: 'Reject' },
  stopWord: (word) => `“${word}”`,
  maxLinks: (max) => `At most ${count(max, { one: 'link', other: 'links' })}`,
  maxCharacters: (max) => `At most ${count(max, { one: 'character', other: 'characters' })}`,
  ruleFacts: (action, isEnabled) => `${action} · ${isEnabled ? 'on' : 'off'}`,
  latinWarning: (action) =>
    // The letters of the example are Cyrillic on purpose.
    // eslint-disable-next-line no-restricted-syntax
    `A word in Latin letters may match a Ukrainian one that looks the same: Latin “cop” and Cyrillic “сор” are equal for the check. It is better to choose “${action}”.`,
  rangeHint: (min, max) => `A whole number from ${min} to ${max}`,
  rangeWrong: (min, max) => `Enter a whole number from ${min} to ${max}`,
  wordRequired: 'Enter a word: it needs at least one letter or digit',
  wordLong: (max) => `The word or phrase must have at most ${max} characters`,
  valueRefused: 'This value cannot be used, check its length and characters',
  tooManyRules: (max) =>
    `There are already ${max} rules. Delete one that you do not need to add a new one.`,
  sameRule: 'This rule already exists',
  addRule: 'Add rule',
  newRule: 'New rule',
  add: 'Add',
  ruleAdded: (rule) => `Added: ${rule}.`,
  ruleSaved: (rule) => `Saved: ${rule}.`,
  ruleGone: (rule) => `The rule ${rule} has already been deleted.`,
  ruleChangedWhileEditing: (rule, facts) =>
    `The rule was changed while you were editing it. Now it is: ${rule}, ${facts}. Save again to replace it with yours.`,
  ruleChanged: 'The rule has changed in the meantime. Check it and try again.',
  editRule: (rule) => `Edit: ${rule}`,
  enable: 'Turn on',
  enableRule: (rule) => `Turn on: ${rule}`,
  ruleEnabled: (rule) => `Turned on: ${rule}.`,
  disable: 'Turn off',
  disableRule: (rule) => `Turn off: ${rule}`,
  ruleDisabled: (rule) => `Turned off: ${rule}.`,
  deleteRule: (rule) => `Delete: ${rule}`,
  ruleDeleted: (rule) => `Deleted: ${rule}.`,
  deleteRuleQuestion: (rule) => `Delete the rule ${rule}?`,
  deleteRuleText: 'If you may need the rule later, you can just turn it off.',

  // Thresholds
  thresholdsTitle: 'Thresholds for categories',
  thresholdsLead:
    'Automatic analyzers give a category of the violation and their confidence in it. The thresholds set the confidence from which content goes to a moderator and from which it is rejected. They do not affect the rules for texts.',
  thresholdsDefault:
    'A category that is not here has the default values: review from 50%, reject from 90%.',
  loadingThresholds: 'Loading thresholds…',
  onlyDefaults: 'All categories have the default values.',
  category: 'Category',
  reviewFrom: 'Review from',
  rejectFrom: 'Reject from',
  addCategory: 'Add category',
  removeCategory: 'Remove category',
  categoryRemoved: 'The category is removed. Save the thresholds to apply the change.',
  saveThresholds: 'Save thresholds',
  thresholdsSaved: 'The thresholds are saved.',
  thresholdsChanged: (saved, button) => (
    <>
      The thresholds were changed while you were editing them. Saved now: {saved}. Save again to
      replace them with yours, or {button('show the saved ones')}.
    </>
  ),
  threshold: (category, review, reject) =>
    `${category}: ${format.number(review)}% / ${format.number(reject)}%`,
  noThresholds: 'no thresholds',
  categoryRequired: 'Enter a category',
  categoryLong: (max) => `At most ${max} characters`,
  categoryRepeated: 'This category is already here',
  reviewAboveReject: 'Not more than “Reject from”',
  percentWrong: 'A number from 0 to 100',
  thresholdRefused: 'This value cannot be used',
};
