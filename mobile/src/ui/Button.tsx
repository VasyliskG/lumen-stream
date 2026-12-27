import { Pressable, StyleSheet } from 'react-native';
import { Icon, type IconName } from './Icon.tsx';
import { Txt } from './Txt.tsx';
import { radius, space, touchSize, useColors } from './theme.ts';

type Props = {
  label: string;
  onPress: () => void;
  icon?: IconName;
  /** A quiet button has only an outline. */
  isQuiet?: boolean;
  isDisabled?: boolean;
  /** For a button that stays pressed. */
  isPressed?: boolean;
  /** What a screen reader says when the label is too short. */
  fullLabel?: string;
};

export function Button(props: Props) {
  const { label, onPress, icon, isQuiet, isDisabled, isPressed, fullLabel } = props;
  const colors = useColors();
  const color = isQuiet ? colors.ink : colors.onAction;
  const background = isPressed ? colors.chosen : isQuiet ? 'transparent' : colors.action;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={fullLabel ?? label}
      accessibilityState={{ disabled: isDisabled, selected: isPressed }}
      disabled={isDisabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        { backgroundColor: background, borderColor: isQuiet ? colors.line : background },
        (pressed || isDisabled) && styles.faded,
      ]}
    >
      {icon && <Icon name={icon} color={color} />}
      <Txt kind="strong" style={[styles.label, { color }]}>
        {label}
      </Txt>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    minHeight: touchSize,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: space.s,
    paddingHorizontal: space.m,
    paddingVertical: space.s,
    borderWidth: 1,
    borderRadius: radius.full,
  },
  label: { flexShrink: 1, textAlign: 'center' },
  faded: { opacity: 0.6 },
});
