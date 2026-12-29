import Svg, { Path } from 'react-native-svg';

/** The icons of the site: lines on a field of 24 by 24. */
const shapes = {
  account: 'M16 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0M4.5 20.5c0-4 3.2-6.5 7.5-6.5s7.5 2.5 7.5 6.5',
  back: 'M15 5l-7 7 7 7',
  catalog: 'M4 4.5h6.5v6H4zM13.5 4.5H20v6h-6.5zM4 13.5h6.5v6H4zM13.5 13.5H20v6h-6.5z',
  comments: 'M4 5h16v11h-9l-4.5 4V16H4z',
  down: 'M5 9l7 7 7-7',
  history: 'M4 12a8 8 0 1 0 2.6-5.9L4 8.5M4 4v4.5h4.5M12 7.5V12l3 2',
  home: 'M4 11l8-7 8 7v9h-5.5v-5.5h-5V20H4z',
  like: 'M12 20C6 15.8 3.5 12.6 3.5 9.2A4.4 4.4 0 0 1 12 7.4a4.4 4.4 0 0 1 8.5 1.8C20.5 12.6 18 15.8 12 20z',
  play: 'M8 5v14l11-7z',
  playlists: 'M4 6h12M4 11h12M4 16h6M14.5 13.5v6l5-3z',
  share: 'M12 15V4M8 7.5L12 4l4 3.5M5 12v8h14v-8',
  shorts: 'M7 3.5h10v17H7zM10.5 9v6l4-3z',
  up: 'M5 15l7-7 7 7',
  video: 'M4 5h16v14H4zM10 9v6l5-3z',
};

export type IconName = keyof typeof shapes;

type Props = { name: IconName; color: string; size?: number; isFilled?: boolean };

/** A picture beside a text, so screen readers skip it. */
export function Icon({ name, color, size = 24, isFilled }: Props) {
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" accessibilityElementsHidden aria-hidden>
      <Path
        d={shapes[name]}
        stroke={color}
        strokeWidth={1.75}
        strokeLinecap="round"
        strokeLinejoin="round"
        fill={isFilled ? color : 'none'}
      />
    </Svg>
  );
}
