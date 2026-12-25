import type { Messages } from '../messages.ts';

export const history: Messages['history'] = {
  loading: 'Loading the history…',
  empty: 'Videos that you have watched will appear here.',
  finished: 'Watched to the end',
  stoppedAt: (time) => `Stopped at ${time}`,
  removeVideo: (title) => `Remove “${title}” from the history`,
  clear: 'Clear history',
  clearQuestion: 'Clear the whole history?',
  clearText:
    'The list of watched videos and the places where you stopped will be deleted. This cannot be undone.',
  clearConfirm: 'Clear',
};
