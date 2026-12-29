import { messages as site } from '../../../frontend/src/i18n/en/index.ts';
import type { Messages } from './messages.ts';

export const en: Messages = {
  ...site,
  mobile: {
    server: 'Server address',
    serverHint: 'The address of the site, for example lumen.example.com',
    serverHintDevelopment: 'The address of the site, for example http://192.168.0.10:3000',
    serverWrong: 'Check the address: it should look like lumen.example.com',
    serverInsecure: 'This version of the application needs a secure address, https://',
    serverUnknown: 'There is no lumen-stream at this address. Check it and the connection.',
    serverSignsOut: 'After a change of the address you will have to sign in again.',
    connect: 'Connect',
    changeServer: 'Change the address',
    language: 'Language',
    // Every language is written in itself.
    languages: { uk: 'Українська', en: 'English' },

    actionFailed: 'It did not work. Try again.',
    accountCreated: 'The account is ready. Sign in to it.',
    goneTitle: 'The video is not available',
    goneText: 'A moderator has hidden it, or the author has deleted it.',
    playlistGone: 'This playlist does not exist, or its owner has closed it.',
    signInForHistory: 'Sign in to see your history and to go on from the same place.',
    signInForPlaylists: 'Sign in to see your playlists.',
    guest: 'You are watching as a guest.',
    feedEmpty: 'There are no new recommendations yet. All videos are in the catalog.',
    nothingFound: 'Nothing found. Try other words or another category.',
    clearSearch: 'Clear the search',

    shorts: {
      title: 'Shorts',
      loading: 'Loading short videos…',
      none: 'There are no short videos yet.',
      end: 'These are all short videos for now.',
      refresh: 'Refresh the feed',
      comments: (n) => `Comments · ${site.format.number(n)}`,
      share: 'Share',
      next: 'Next video',
      previous: 'Previous video',
      back: 'Back',
    },
  },
};
