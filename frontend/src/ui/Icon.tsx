/** All icons of the site: lines on a field of 24 by 24. */
const shapes = {
  add: 'M12 5v14M5 12h14',
  admin:
    'M12.5 8.5a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0M3 20c0-3.6 2.6-6 6-6 1.6 0 3 .5 4 1.4M17.5 13v7M14.5 15l6 3.5M20.5 15l-6 3.5',
  bell: 'M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15zM10 20.5a2 2 0 0 0 4 0',
  catalog: 'M4 4.5h6.5v6H4zM13.5 4.5H20v6h-6.5zM4 13.5h6.5v6H4zM13.5 13.5H20v6h-6.5z',
  close: 'M6 6l12 12M18 6L6 18',
  dark: 'M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z',
  fold: 'M14.5 6l-6 6 6 6',
  history: 'M4 12a8 8 0 1 0 2.6-5.9L4 8.5M4 4v4.5h4.5M12 7.5V12l3 2',
  home: 'M4 11l8-7 8 7v9h-5.5v-5.5h-5V20H4z',
  lamp: 'M9 17.5h6M10 20.5h4M8.5 14.5a6 6 0 1 1 7 0v3h-7z',
  light:
    'M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0M12 3v1.5M12 19.5V21M3 12h1.5M19.5 12H21M5.6 5.6l1.1 1.1M17.3 17.3l1.1 1.1M5.6 18.4l1.1-1.1M17.3 6.7l1.1-1.1',
  moderation:
    'M12 3.5l7.5 2.7v5c0 4.6-3 7.8-7.5 9.3-4.5-1.5-7.5-4.7-7.5-9.3v-5zM8.5 12l2.5 2.5 4.5-5',
  playlists: 'M4 6h12M4 11h12M4 16h6M14.5 13.5v6l5-3z',
  search: 'M16 16l4.5 4.5M17.5 11a6.5 6.5 0 1 1-13 0 6.5 6.5 0 0 1 13 0',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.5v5M9 14.5v5',
  signOut: 'M10 4H5v16h5M9.5 12H20M16 8l4 4-4 4',
  studio: 'M3.5 6.5h12v11h-12zM15.5 10.5l5-3v9l-5-3',
  subscriptions: 'M4 9h16v11H4zM6 6h12M8 3h8M10.5 12v5l4-2.5z',
  system: 'M3.5 5h17v11h-17zM8.5 20h7M12 16v4',
  video: 'M4 5h16v14H4zM10 9v6l5-3z',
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
