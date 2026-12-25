import type { Messages } from '../messages.ts';
import { count } from './format.ts';

export const common: Messages['common'] = {
  languageFailed:
    'Could not change the language. Check your internet connection and reload the page.',

  // Header
  toHome: 'lumen-stream, home page',
  account: 'Account',
  signIn: 'Sign in',
  createAccount: 'Create account',
  subscriptions: 'Subscriptions',
  history: 'History',
  playlists: 'Playlists',
  studio: 'Studio',
  moderation: 'Moderation',
  admin: 'Administration',
  signOut: 'Sign out',
  menu: (name) => `Menu: ${name}`,

  // Buttons
  save: 'Save',
  saveChanges: 'Save changes',
  saved: 'Saved',
  cancel: 'Cancel',
  edit: 'Edit',
  remove: 'Remove',
  delete: 'Delete',
  keep: 'Keep',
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
  tags: 'Tags',
  views: (n) => count(n, { one: 'view', other: 'views' }),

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
  notFoundText: (link) => <>The address may have a mistake. {link('Go to the home page')}.</>,
  errorTitle: 'Error',
  errorHeading: 'The page did not open',
  reload: 'Reload the page',
};
