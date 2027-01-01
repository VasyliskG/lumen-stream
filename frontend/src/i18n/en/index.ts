import { account } from './account.ts';
import type { Messages } from '../messages.ts';
import { admin } from './admin.ts';
import { auth } from './auth.tsx';
import { catalog } from './catalog.tsx';
import { common } from './common.ts';
import { community } from './community.ts';
import { format } from './format.ts';
import { history } from './history.ts';
import { interests } from './interests.tsx';
import { moderation } from './moderation.tsx';
import { notifications } from './notifications.ts';
import { playlists } from './playlists.ts';
import { shorts } from './shorts.tsx';
import { social } from './social.ts';
import { studio } from './studio.ts';
import { watch } from './watch.ts';

export const messages: Messages = {
  account,
  format,
  common,
  auth,
  catalog,
  watch,
  social,
  shorts,
  community,
  playlists,
  history,
  interests,
  studio,
  moderation,
  notifications,
  admin,
};
