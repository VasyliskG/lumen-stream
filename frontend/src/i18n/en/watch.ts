import type { Messages } from '../messages.ts';

export const watch: Messages['watch'] = {
  playbackFailed: 'The video could not be played.',
  quality: 'Quality',
  automatic: 'Automatic',
  automaticNow: (quality) => `Automatic (${quality})`,
  notPublished: 'The video is not published yet: only the author and moderators can see it.',
  editVideo: 'Edit',
  similar: 'Similar videos',
  similarFailed: 'Similar videos could not be loaded.',
};
