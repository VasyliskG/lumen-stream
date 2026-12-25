import type { ReasonCode } from '../api/client.ts';
import { labelOf, type Messages } from '../i18n/messages.ts';

/** The text of an automatic reason. The words of a moderator stay as they are. */
export function reasonText(t: Messages, reason: string): string {
  // The type notices a code of the contract that has no text.
  const texts: Record<ReasonCode, string> = t.common.reasons;
  return labelOf(texts, reason) ?? reason;
}
