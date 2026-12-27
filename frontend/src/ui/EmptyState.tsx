import type { ReactNode } from 'react';
import { Icon, type IconName } from './Icon.tsx';

type Props = {
  icon: IconName;
  children: ReactNode;
  /** Links or buttons that tell what to do next. */
  actions?: ReactNode;
};

/** Stands in place of an empty list. */
export function EmptyState({ icon, children, actions }: Props) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Icon name={icon} />
      </span>
      <p className="lead">{children}</p>
      {actions && <div className="empty-actions">{actions}</div>}
    </div>
  );
}
