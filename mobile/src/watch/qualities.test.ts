import { parseQualities } from './qualities.ts';

test('reads the names and the addresses in the order of the server', () => {
  const master = `#EXTM3U
#EXT-X-VERSION:3
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-STREAM-INF:BANDWIDTH=2928000,NAME="720p"
720.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=928000,NAME="360p"
360.m3u8
`;
  expect(parseQualities(master)).toEqual([
    { name: '720p', playlist: '720.m3u8' },
    { name: '360p', playlist: '360.m3u8' },
  ]);
});

test('ignores addresses that are not in the contract', () => {
  expect(parseQualities('#EXT-X-STREAM-INF:NAME="x"\nhttps://other.example/1.m3u8')).toEqual([]);
  expect(parseQualities('')).toEqual([]);
});
