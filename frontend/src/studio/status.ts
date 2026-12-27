import type { StudioVideo, VideoStatus } from '../api/client.ts';
import { labelOf, type Messages } from '../i18n/messages.ts';
import { reasonText } from '../ui/reasonText.ts';

// An object, so TypeScript notices a status that is missing here.
const known: Record<VideoStatus, true> = {
  awaiting_upload: true,
  uploaded: true,
  processing: true,
  failed: true,
  moderation: true,
  review: true,
  published: true,
  rejected: true,
};
export const videoStatuses = Object.keys(known) as VideoStatus[];

export function isVideoStatus(value: string | null): value is VideoStatus {
  return value !== null && Object.hasOwn(known, value);
}

/** Tells the author what to do about a failed or rejected video. */
export function explainReason(t: Messages, { status, reason }: StudioVideo): string | null {
  if (status === 'failed') {
    return labelOf(t.studio.failures, reason ?? '') ?? t.studio.failures.processing_failed;
  }
  if (status === 'rejected') return reason && reasonText(t, reason);
  return null;
}

/** The files are ready, so the author can watch the video before others do. */
export function canWatch(status: VideoStatus): boolean {
  return ['moderation', 'review', 'published', 'rejected'].includes(status);
}

/** The author can send a file only while the video has none. */
export function needsFile(status: VideoStatus): boolean {
  return status === 'awaiting_upload' || status === 'failed';
}

/** What the author waits for. A stopped video has a reason instead. */
export function waitingHint(t: Messages, status: VideoStatus): string | undefined {
  if (status === 'uploaded' || status === 'processing') return t.studio.waiting.processing;
  if (status === 'moderation' || status === 'review') return t.studio.waiting.check;
  return undefined;
}
