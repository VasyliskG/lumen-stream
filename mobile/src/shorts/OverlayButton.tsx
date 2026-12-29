import { Pressable, StyleSheet } from 'react-native';
import { Icon, type IconName } from '../ui/Icon.tsx';
import { Txt } from '../ui/Txt.tsx';
import { darkColors, overVideo, radius, space, touchSize } from '../ui/theme.ts';

type Props = {
  icon?: IconName;
  /** What is seen under the icon. */
  text?: string;
  /** What a screen reader says. */
  label: string;
  isPressed?: boolean;
  onPress: () => void;
};

/** A button on a video. Its own shade keeps it visible on a white picture. */
export function OverlayButton({ icon, text, label, isPressed, onPress }: Props) {
  const color = isPressed ? darkColors.light : overVideo.ink;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={isPressed === undefined ? undefined : { selected: isPressed }}
      onPress={onPress}
      style={({ pressed }) => [styles.button, pressed && styles.pressed]}
    >
      {icon && <Icon name={icon} color={color} isFilled={isPressed} />}
      {text !== undefined && (
        <Txt kind="small" maxFontSizeMultiplier={1.5} style={{ color }}>
          {text}
        </Txt>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    minWidth: touchSize,
    minHeight: touchSize,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space.s,
    paddingVertical: space.xs,
    borderRadius: radius.l,
    backgroundColor: overVideo.shade,
  },
  pressed: { opacity: 0.6 },
});
