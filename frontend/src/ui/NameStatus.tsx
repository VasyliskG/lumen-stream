import type { NameCheck } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { reasonText } from './reasonText.ts';
import { Status } from './Status.tsx';

type Props = {
  check: NameCheck;
  /** What others see until the name is approved. */
  note?: string;
};

/** Tells the owner that others do not see the name of a channel or a playlist yet. */
export function NameStatus({ check, note }: Props) {
  const t = useMessages();
  if (!check || check.status === 'published') return null;
  return (
    <div className="name-status">
      <Status status={check.status}>{t.studio.statuses[check.status]}</Status>
      {check.reason && <p className="status-reason">{reasonText(t, check.reason)}</p>}
      {note && <p className="status-reason">{note}</p>}
    </div>
  );
}
