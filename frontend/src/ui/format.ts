const locale = 'uk';

const dateFormat = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' });
const megabytes = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 });

export function formatDate(iso: string): string {
  return dateFormat.format(new Date(iso));
}

export function formatMegabytes(bytes: number): string {
  return `${megabytes.format(bytes / (1 << 20))} МБ`;
}

/** 65 seconds is 1:05, an hour and one second is 1:00:01. */
export function formatDuration(ms: number): string {
  const total = Math.round(ms / 1000);
  const parts = [Math.floor(total / 3600), Math.floor(total / 60) % 60, total % 60];
  if (parts[0] === 0) parts.shift();
  return parts.map((part, i) => (i === 0 ? part : String(part).padStart(2, '0'))).join(':');
}
