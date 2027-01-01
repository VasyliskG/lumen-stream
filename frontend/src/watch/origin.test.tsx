import { describe, expect, it } from 'vitest';
import { from, originOf } from './origin.ts';

const site = window.location.origin;
/** The first page of a tab. */
const opened = { key: 'default', state: null, search: '' };

describe('the place from where a viewer comes', () => {
  it('is the link that was clicked', () => {
    const place = { ...opened, key: 'x1', state: from('search', 'говерла') };
    expect(originOf(place, '')).toEqual({ source: 'search', searchQuery: 'говерла' });
    // After a reload the state is still there.
    expect(originOf({ ...opened, state: from('home') }, 'https://example.com/')).toEqual({
      source: 'home',
    });
    expect(originOf({ ...opened, key: 'x1' }, '')).toEqual({ source: 'other' });
  });

  it.each([
    ['', 'external'],
    ['https://example.com/', 'external'],
    [`${site}.example.com/`, 'external'],
    [`${site}/`, 'home'],
    [`${site}/videos/v1`, 'similar'],
    [`${site}/channels/c1/shorts`, 'channel'],
    [`${site}/videos`, 'other'],
    [`${site}/history`, 'other'],
  ])('in a new tab from "%s" is %s', (referrer, source) => {
    expect(originOf(opened, referrer)).toEqual({ source });
  });

  it('in a new tab keeps the search and the playlist', () => {
    expect(originOf(opened, `${site}/videos?q=+море+`)).toEqual({
      source: 'search',
      searchQuery: 'море',
    });
    expect(originOf({ ...opened, search: '?list=p1' }, `${site}/playlists/p1`)).toEqual({
      source: 'playlist',
    });
  });
});
