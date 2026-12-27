import type { ReactNode } from 'react';
import { ActivityIndicator, StyleSheet, View } from 'react-native';
import { useMessages } from '../i18n/messages.ts';
import { Button } from './Button.tsx';
import { errorMessage } from './errorMessage.ts';
import { Txt } from './Txt.tsx';
import { space, useColors } from './theme.ts';

export function Loading({ label }: { label: string }) {
  const colors = useColors();
  return (
    <View
      style={styles.state}
      accessible
      accessibilityLabel={label}
      accessibilityLiveRegion="polite"
    >
      <ActivityIndicator size="large" color={colors.action} />
    </View>
  );
}

/** Says why there is nothing, and lets the user ask again. */
export function Failure({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const t = useMessages();
  return (
    <View style={styles.state} accessibilityLiveRegion="polite">
      <Txt style={styles.text}>{errorMessage(error)(t)}</Txt>
      <Button label={t.common.tryAgain} onPress={onRetry} />
    </View>
  );
}

export function Empty({
  title,
  text,
  children,
}: {
  title?: string;
  text: string;
  children?: ReactNode;
}) {
  return (
    <View style={styles.state}>
      {title && (
        <Txt kind="heading" style={styles.text}>
          {title}
        </Txt>
      )}
      <Txt tone="muted" style={styles.text}>
        {text}
      </Txt>
      {children}
    </View>
  );
}

const styles = StyleSheet.create({
  state: { padding: space.l, gap: space.m, alignItems: 'center' },
  text: { textAlign: 'center' },
});
