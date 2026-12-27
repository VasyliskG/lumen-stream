import type { Messages } from '../messages.ts';
import { count, format } from './format.ts';

export const playlists: Messages['playlists'] = {
  loadingAll: 'Loading playlists…',
  none: 'You have no playlists yet.',
  create: 'Create playlist',
  createShort: 'Create',
  new: 'New playlist',
  title: 'Playlist title',
  isPublic: 'Public: everyone who has the link can open it',
  hiddenUntilChecked: 'Others can open the playlist when its title is approved.',
  titleRequired: 'Enter a title',
  titleLong: (max) => `The title must have at most ${max} characters`,
  titleRefused: 'This title cannot be used, check its length and characters',
  tooMany: 'You already have 200 playlists. Delete one that you do not need to create a new one.',
  facts: (isPublic, videos) =>
    `${isPublic ? 'Public' : 'Private'} · ${count(videos, { one: 'video', other: 'videos' })}`,
  editOne: (title) => `Edit “${title}”`,
  deleteOne: (title) => `Delete “${title}”`,
  deleteQuestion: (title) => `Delete “${title}”?`,
  deleteText: 'The videos will stay, but the playlist cannot be restored.',

  add: 'Add to playlist',
  close: 'Close',
  createAndAdd: 'Create and add',
  notAdded: (title) =>
    `The playlist “${title}” was created, but the video was not added. Mark it in the list.`,
  full: 'This playlist already has 500 videos, no more can be added.',

  playlist: 'Playlist',
  loadingOne: 'Loading the playlist…',
  mine: 'My playlists',
  empty: 'There are no videos here yet.',
  emptyOwn: 'There are no videos here yet. Open a video and press “Add to playlist”.',
  drag: 'Drag to change the order',
  up: 'Up',
  moveUp: (title) => `Up: “${title}”`,
  down: 'Down',
  moveDown: (title) => `Down: “${title}”`,
  removeVideo: (title) => `Remove “${title}” from the playlist`,
  place: (place, total) => `Place ${format.number(place)} of ${format.number(total)}`,
  changed: 'The list of videos has changed in the meantime. Check it and try again.',
};
