/** With a playlist the page of the video also shows its other videos. With a time the
 * video begins there. */
export function watchUrl(videoId: string, playlistId?: string, startMs?: number): string {
  const params = new URLSearchParams({
    ...(playlistId && { list: playlistId }),
    ...(startMs !== undefined && { t: String(Math.floor(startMs / 1000)) }),
  });
  return `/videos/${videoId}${params.size ? `?${params}` : ''}`;
}

/** The time of the address in milliseconds, if it has one. */
export function startOf(search: URLSearchParams): number | undefined {
  const seconds = search.get('t');
  return seconds && /^\d{1,6}$/.test(seconds) ? Number(seconds) * 1000 : undefined;
}
