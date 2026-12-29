import { useColorScheme } from 'react-native';

// The colours of the site, see frontend/src/styles/base.css.
const lightColors = {
  wall: '#f7f8fc',
  screen: '#ffffff',
  raised: '#e9ecf6',
  /** The player is dark in both themes. */
  room: '#151a33',
  ink: '#1b2142',
  muted: '#59607f',
  line: '#7f87a8',
  hairline: '#d9deed',
  /** The light of the lamp means "now": the place where the viewer stopped. */
  light: '#ffd97a',
  /** The same light as a thin line: yellow is not visible on white. */
  lightLine: '#956700',
  action: '#3346c8',
  onAction: '#ffffff',
  error: '#b3202a',
  chosen: '#dfe4fb',
};

type Colors = typeof lightColors;

export const darkColors: Colors = {
  wall: '#151a33',
  screen: '#1e2446',
  raised: '#283058',
  room: '#151a33',
  ink: '#eef1fa',
  muted: '#a3abcb',
  line: '#7a84b0',
  hairline: '#303963',
  light: '#ffd97a',
  lightLine: '#ffd97a',
  action: '#8fa0ff',
  onAction: '#151a33',
  error: '#ff9c9c',
  chosen: '#36417a',
};

/** The colours of the theme that is chosen in the application or in the phone. */
export const useColors = (): Colors => (useColorScheme() === 'dark' ? darkColors : lightColors);

/** On a video, which can be white or black: white on this shade is readable on both. */
export const overVideo = { ink: '#ffffff', shade: 'rgba(0, 0, 0, 0.6)' };

export const space = { xs: 4, s: 8, m: 16, l: 24, xl: 32 };
export const radius = { s: 6, m: 12, l: 24, full: 100 };
/** A finger needs this much. */
export const touchSize = 48;
