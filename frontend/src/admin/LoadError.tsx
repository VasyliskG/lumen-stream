import { useMessages } from '../i18n/context.ts';
import type { Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { useAccessCheck } from './access.ts';

type Props = { error: Error | null; describe?: (error: unknown) => Text };

/** Tells why a list did not load. */
export function LoadError({ error, describe = errorMessage }: Props) {
  const t = useMessages();
  useAccessCheck(error);
  return <div role="alert">{error && <p className="form-error">{describe(error)(t)}</p>}</div>;
}
