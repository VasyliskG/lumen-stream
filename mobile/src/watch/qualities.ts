export type Quality = { name: string; playlist: string };

/** The playlist that lets the player choose by the speed of the connection. */
export const automatic = 'master.m3u8';

/** The qualities that the main playlist lists, best first. */
export function parseQualities(master: string): Quality[] {
  const lines = master.split(/\r?\n/);
  return lines.flatMap((line, i) => {
    const name = /^#EXT-X-STREAM-INF:.*\bNAME="([^"]+)"/.exec(line)?.[1];
    const playlist = lines[i + 1]?.trim();
    // The name goes into an address, so it must be exactly what the contract describes.
    return name && playlist && /^\d+\.m3u8$/.test(playlist) ? [{ name, playlist }] : [];
  });
}
