import type { Messages } from '../messages.ts';
import { count } from './format.ts';

export const common: Messages['common'] = {
  languageFailed:
    'Could not change the language. Check your internet connection and reload the page.',

  // Header and sections
  toHome: 'lumen-stream, home page',
  account: 'Account',
  toContent: 'Skip to the content',
  sections: 'Site sections',
  home: 'Home',
  foldSections: 'Collapse',
  settings: 'Language and theme',
  theme: 'Theme',
  themes: { system: 'Same as the system', light: 'Light', dark: 'Dark' },
  signIn: 'Sign in',
  createAccount: 'Create account',
  subscriptions: 'Subscriptions',
  history: 'History',
  playlists: 'Playlists',
  workSections: { studio: 'Studio', moderation: 'Moderation', admin: 'Administration' },
  signOut: 'Sign out',
  menu: (name) => `Menu: ${name}`,

  // Buttons
  save: 'Save',
  saveChanges: 'Save changes',
  saved: 'Saved',
  cancel: 'Cancel',
  close: 'Close',
  actions: 'Actions',
  edit: 'Edit',
  remove: 'Remove',
  delete: 'Delete',
  showMore: 'Show more',
  tryAgain: 'Try again',
  wait: 'Please wait…',
  showPassword: 'Show password',
  hidePassword: 'Hide password',
  show: 'Show',
  hide: 'Hide',

  // Videos
  video: 'Video',
  loadingVideo: 'Loading the video…',
  loadingVideos: 'Loading videos…',
  watchedPart: 'Watched',
  tags: 'Tags',
  views: (n) => count(n, { one: 'view', other: 'views' }),

  // Data of the server
  // A category that was added before the translation has only the Ukrainian name.
  categoryName: ({ name, nameEn }) => nameEn ?? name,
  reasons: {
    no_violations: 'No violations found.',
    reported_before:
      'The previous version was rejected after reports of viewers, so a moderator has to look at the new one too.',
    video_violation: 'The check has found a violation of the platform rules in the video.',
    video_title:
      'The title breaks the platform rules. Change it, and the video will be checked again.',
    video_description:
      'The description breaks the platform rules. Change it, and the video will be checked again.',
    video_tags:
      'The tags break the platform rules. Change them, and the video will be checked again.',
    video_frames: 'The video has frames that break the platform rules.',
    video_not_checked: 'The automatic check could not process this video.',
    comment_violation:
      'The comment breaks the platform rules. Change the text, and the comment will be checked again.',
    comment_not_checked: 'The automatic check could not process this comment.',
    channel_violation:
      'The name or the description of the channel breaks the platform rules. Change them, and the channel will be checked again.',
    channel_title:
      'The name of the channel breaks the platform rules. Change it, and the channel will be checked again.',
    channel_description:
      'The description of the channel breaks the platform rules. Change it, and the channel will be checked again.',
    channel_not_checked:
      'The automatic check could not process the name and the description of the channel.',
    playlist_title:
      'The title of the playlist breaks the platform rules. Change it, and the playlist will be checked again.',
    playlist_not_checked: 'The automatic check could not process the title of the playlist.',
    post_violation:
      'The post breaks the platform rules. Change it, and the post will be checked again.',
    post_text:
      'The text of the post breaks the platform rules. Change it, and the post will be checked again.',
    post_images:
      'An image breaks the platform rules. Remove it, and the post will be checked again.',
    post_poll:
      'An answer of the poll breaks the platform rules. Change it, and the post will be checked again.',
    post_not_checked: 'The automatic check could not process this post.',
    subtitles_violation:
      'The text of the subtitles breaks the rules of the platform. Change it, and the subtitles will be checked again.',
    subtitles_not_checked: 'The automatic check could not process the text of the subtitles.',
  },

  // Errors
  offline: 'Cannot reach the server. Check your internet connection and try again.',
  tooManyAttempts: (minutes) =>
    `Too many attempts. Try again in ${count(minutes, { one: 'minute', other: 'minutes' })}.`,
  sessionExpired: 'Your session has ended. Sign in again.',
  serverDown: 'The server is temporarily unavailable. Try again a little later.',
  actionFailed: 'Something went wrong. Reload the page and try again.',

  // Error pages
  notFoundTitle: 'Page not found',
  notFoundHeading: 'There is no such page',
  notFoundText: 'The address may have a mistake, or the page has been deleted.',
  goHome: 'Go to the home page',
  goToCatalog: 'Open the catalog',
  errorTitle: 'Error',
  errorHeading: 'The page did not open',
  reload: 'Reload the page',
};
