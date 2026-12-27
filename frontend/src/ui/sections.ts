import type { User } from '../api/client.ts';
import { isAdmin, isModerator } from '../auth/guards.ts';

/** Sections for work with the site. The name is also the address. */
export function workSections(user: User) {
  const names: ('studio' | 'moderation' | 'admin')[] = ['studio'];
  if (isModerator(user)) names.push('moderation');
  if (isAdmin(user)) names.push('admin');
  return names;
}
