import { useState, type ComponentProps } from 'react';
import { StyleSheet, TextInput, View } from 'react-native';
import { useMessages, type Text } from '../i18n/messages.ts';
import { Button } from './Button.tsx';
import { Txt } from './Txt.tsx';
import { radius, space, touchSize, useColors } from './theme.ts';

type Props = Omit<ComponentProps<typeof TextInput>, 'style'> & {
  label: string;
  hint?: string;
  error?: Text;
  isPassword?: boolean;
};

export function Field({ label, hint, error, isPassword, ...input }: Props) {
  const t = useMessages();
  const colors = useColors();
  const [isShown, setShown] = useState(false);
  const explanation = error?.(t) ?? hint;
  return (
    <View style={styles.field}>
      {/* The field says it itself. */}
      <Txt kind="strong" accessibilityElementsHidden importantForAccessibility="no">
        {label}
      </Txt>
      <TextInput
        accessibilityLabel={label}
        accessibilityHint={explanation}
        secureTextEntry={isPassword && !isShown}
        placeholderTextColor={colors.muted}
        style={[
          styles.input,
          {
            color: colors.ink,
            backgroundColor: colors.screen,
            borderColor: error ? colors.error : colors.line,
          },
        ]}
        {...input}
      />
      {explanation && (
        <Txt
          kind="small"
          tone={error ? 'error' : 'muted'}
          accessibilityLiveRegion={error ? 'polite' : 'none'}
        >
          {explanation}
        </Txt>
      )}
      {isPassword && (
        <Button
          isQuiet
          label={isShown ? t.common.hidePassword : t.common.showPassword}
          onPress={() => setShown(!isShown)}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  field: { gap: space.xs },
  input: {
    minHeight: touchSize,
    paddingHorizontal: space.m,
    paddingVertical: space.s,
    borderWidth: 1,
    borderRadius: radius.m,
    fontSize: 16,
  },
});
