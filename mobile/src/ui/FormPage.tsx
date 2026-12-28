import type { ReactNode } from 'react';
import { KeyboardAvoidingView, ScrollView, StyleSheet } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { space } from './theme.ts';

/** A page with fields that the keyboard does not cover. */
export function FormPage({ children }: { children: ReactNode }) {
  const { bottom } = useSafeAreaInsets(); // the buttons of the system
  return (
    <KeyboardAvoidingView behavior="padding" style={styles.page}>
      <ScrollView
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={[styles.content, { paddingBottom: space.m + bottom }]}
      >
        {children}
      </ScrollView>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  page: { flex: 1 },
  content: { padding: space.m, gap: space.m },
});
