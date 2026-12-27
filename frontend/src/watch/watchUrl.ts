/** With a playlist the page of the video also shows its other videos. */
export function watchUrl(videoId: string, playlistId?: string): string {
  return `/videos/${videoId}${playlistId ? `?${new URLSearchParams({ list: playlistId })}` : ''}`;
}
