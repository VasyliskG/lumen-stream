import type { StudioVideo, VideoStatus } from '../api/client.ts';

export const statusLabels: Record<VideoStatus, string> = {
  awaiting_upload: 'Файл не завантажено',
  uploaded: 'У черзі на обробку',
  processing: 'Обробляється',
  failed: 'Не вдалося обробити',
  moderation: 'На перевірці',
  review: 'Перевіряє модератор',
  published: 'Опубліковано',
  rejected: 'Відхилено',
};

export function isVideoStatus(value: string | null): value is VideoStatus {
  return value !== null && Object.hasOwn(statusLabels, value);
}

const failures: Record<string, string> = {
  not_a_video: 'У файлі немає відео або він пошкоджений. Завантажте інший файл.',
  too_long: 'Відео довше за 15 хвилин. Скоротіть його й завантажте ще раз.',
  unsupported_resolution: 'Така роздільність не підтримується. Завантажте інший файл.',
  processing_failed: 'Під час обробки стався збій. Завантажте файл ще раз.',
};

/** Tells the author what to do about a failed or rejected video. */
export function explainReason({ status, reason }: StudioVideo): string | null {
  if (status === 'failed') return failures[reason ?? ''] ?? failures.processing_failed ?? null;
  if (status === 'rejected') return reason;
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
