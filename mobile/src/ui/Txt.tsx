import { Text, type TextProps } from 'react-native';
import { useColors } from './theme.ts';

const kinds = {
  title: { fontSize: 24, fontWeight: '600' },
  heading: { fontSize: 18, fontWeight: '600' },
  strong: { fontSize: 16, fontWeight: '600' },
  body: { fontSize: 16 },
  small: { fontSize: 14 },
} as const;

type Props = TextProps & { kind?: keyof typeof kinds; tone?: 'ink' | 'muted' | 'error' };

/** All texts. The size follows the settings of the phone, so no parent has a fixed height. */
export function Txt({ kind = 'body', tone = 'ink', style, ...props }: Props) {
  const colors = useColors();
  const isHeading = kind === 'title' || kind === 'heading';
  return (
    <Text
      accessibilityRole={isHeading ? 'header' : undefined}
      style={[kinds[kind], { color: colors[tone] }, style]}
      {...props}
    />
  );
}
