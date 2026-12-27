import { useMessages } from '../i18n/context.ts';
import { Icon } from './Icon.tsx';
import { showToast, useToast } from './showToast.ts';

/** The place for short messages about failures that belong to no part of the page. */
export function Toast() {
  const t = useMessages();
  const text = useToast();
  if (!text) return null;
  return (
    <div className="toast">
      <p role="alert">{text(t)}</p>
      <button
        type="button"
        className="icon-button"
        aria-label={t.common.close}
        onClick={() => showToast()}
      >
        <Icon name="close" />
      </button>
    </div>
  );
}
