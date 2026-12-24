import { NavLink } from 'react-router';

/** Links between the pages of moderators. */
export function ModerationNav() {
  return (
    <nav className="categories" aria-label="Розділи модерації">
      <NavLink to="/moderation" end>
        Черга
      </NavLink>
      <NavLink to="/moderation/rules">Правила й пороги</NavLink>
    </nav>
  );
}
