/** All icons of the site: lines on a field of 24 by 24. */
const shapes = {
  add: 'M12 5v14M5 12h14',
  admin:
    'M12.5 8.5a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0M3 20c0-3.6 2.6-6 6-6 1.6 0 3 .5 4 1.4M17.5 13v7M14.5 15l6 3.5M20.5 15l-6 3.5',
  appeal: 'M12 4v16M8 20h8M5 7h14M5 7l-2.5 6h5zM19 7l-2.5 6h5z',
  bell: 'M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15zM10 20.5a2 2 0 0 0 4 0',
  catalog: 'M4 4.5h6.5v6H4zM13.5 4.5H20v6h-6.5zM4 13.5h6.5v6H4zM13.5 13.5H20v6h-6.5z',
  blocked: 'M20 12a8 8 0 1 1-16 0 8 8 0 0 1 16 0M6.4 6.4l11.2 11.2',
  close: 'M6 6l12 12M18 6L6 18',
  comment: 'M4 5h16v11.5h-8L7.5 20v-3.5H4z',
  community: 'M3.5 4.5h12.5v8.5H9L5.5 16v-3h-2zM19 9h1.5v8.5h-2v3L15 17.5H9.5',
  dark: 'M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z',
  done: 'M20 12a8 8 0 1 1-16 0 8 8 0 0 1 16 0M8.5 12.2l2.5 2.5 4.5-5',
  down: 'M12 5v14M6 13l6 6 6-6',
  drag: 'M5 9h14M5 15h14',
  exitFullscreen: 'M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5',
  fold: 'M14.5 6l-6 6 6 6',
  fullscreen: 'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5',
  history: 'M4 12a8 8 0 1 0 2.6-5.9L4 8.5M4 4v4.5h4.5M12 7.5V12l3 2',
  home: 'M4 11l8-7 8 7v9h-5.5v-5.5h-5V20H4z',
  image: 'M4 5h16v14H4zM4 16l4.5-4.5 4 4 2.5-2.5 5 5M15.5 9.5h.01',
  lamp: 'M9 17.5h6M10 20.5h4M8.5 14.5a6 6 0 1 1 7 0v3h-7z',
  like: 'M12 20C6 15.8 3.5 12.6 3.5 9.2A4.4 4.4 0 0 1 12 7.4a4.4 4.4 0 0 1 8.5 1.8C20.5 12.6 18 15.8 12 20z',
  light:
    'M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0M12 3v1.5M12 19.5V21M3 12h1.5M19.5 12H21M5.6 5.6l1.1 1.1M17.3 17.3l1.1 1.1M5.6 18.4l1.1-1.1M17.3 6.7l1.1-1.1',
  link: 'M10 14a4 4 0 0 0 5.7 0l3.1-3.1a4 4 0 0 0-5.7-5.7L11.8 6.5M14 10a4 4 0 0 0-5.7 0l-3.1 3.1a4 4 0 0 0 5.7 5.7l1.3-1.3',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  moderation:
    'M12 3.5l7.5 2.7v5c0 4.6-3 7.8-7.5 9.3-4.5-1.5-7.5-4.7-7.5-9.3v-5zM8.5 12l2.5 2.5 4.5-5',
  muted: 'M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM16 9.5l5 5M21 9.5l-5 5',
  pause: 'M8 5v14M16 5v14',
  pictureInPicture: 'M20.5 10V5h-17v14H11M13.5 13h7v6h-7z',
  pin: 'M9 4h6M10 4v6l-3 3.5h10L14 10V4M12 13.5V20',
  play: 'M7 4.5v15l12-7.5z',
  playlists: 'M4 6h12M4 11h12M4 16h6M14.5 13.5v6l5-3z',
  poll: 'M5 20V11M12 20V4M19 20v-6',
  replay: 'M20 12a8 8 0 1 1-2.6-5.9L20 8.5M20 4v4.5h-4.5',
  report: 'M5.5 21V4M5.5 4.5h12l-2.5 4 2.5 4h-12',
  search: 'M16 16l4.5 4.5M17.5 11a6.5 6.5 0 1 1-13 0 6.5 6.5 0 0 1 13 0',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.5v5M9 14.5v5',
  shorts: 'M7 3.5h10v17H7zM10.5 9v6l4-3z',
  signOut: 'M10 4H5v16h5M9.5 12H20M16 8l4 4-4 4',
  studio: 'M3.5 6.5h12v11h-12zM15.5 10.5l5-3v9l-5-3',
  subscriptions: 'M4 9h16v11H4zM6 6h12M8 3h8M10.5 12v5l4-2.5z',
  subtitles: 'M3.5 5.5h17v13h-17zM6.5 12h4M13 12h4.5M6.5 15h7M16 15h1.5',
  system: 'M3.5 5h17v11h-17zM8.5 20h7M12 16v4',
  up: 'M12 19V5M6 11l6-6 6 6',
  video: 'M4 5h16v14H4zM10 9v6l5-3z',
  volume: 'M4 9.5v5h3.5L12 18.5v-13L7.5 9.5zM15.5 9a4.2 4.2 0 0 1 0 6M18 6.5a7.8 7.8 0 0 1 0 11',
  warning: 'M12 4l9 15.5H3zM12 10v4.5M12 17v.2',
  wide: 'M3 6.5h18v11H3zM9 9.5L6.5 12 9 14.5M15 9.5l2.5 2.5-2.5 2.5',
};

export type IconName = keyof typeof shapes;

/** A picture beside a text, so screen readers skip it. */
export function Icon({ name }: { name: IconName }) {
  return (
    <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
      <path d={shapes[name]} />
    </svg>
  );
}
