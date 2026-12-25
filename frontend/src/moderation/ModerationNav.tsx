import { NavLink } from 'react-router';
import { useMessages } from '../i18n/context.ts';

/** Links between the pages of moderators. */
export function ModerationNav() {
  const t = useMessages();
  return (
    <nav className="categories" aria-label={t.moderation.sections}>
      <NavLink to="/moderation" end>
        {t.moderation.queue}
      </NavLink>
      <NavLink to="/moderation/rules">{t.moderation.rulesAndThresholds}</NavLink>
    </nav>
  );
}
