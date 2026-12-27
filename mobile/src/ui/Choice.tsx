import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Txt } from './Txt.tsx';
import { radius, space, touchSize, useColors } from './theme.ts';

type Props<Value> = {
  label: string;
  value: Value;
  options: { value: Value; label: string }[];
  onChoose: (value: Value) => void;
};

/** One of several values, in a row that scrolls to the side. */
export function Choice<Value extends string | number>(props: Props<Value>) {
  const { label, value, options, onChoose } = props;
  const colors = useColors();
  return (
    <ScrollView
      horizontal
      showsHorizontalScrollIndicator={false}
      keyboardShouldPersistTaps="handled"
      style={styles.scroll}
    >
      <View accessibilityRole="radiogroup" accessibilityLabel={label} style={styles.row}>
        {options.map((option) => {
          const isChosen = option.value === value;
          return (
            <Pressable
              key={option.value}
              accessibilityRole="radio"
              accessibilityState={{ checked: isChosen }}
              // A screen reader stops here without the name of the group.
              accessibilityLabel={`${label}: ${option.label}`}
              onPress={() => onChoose(option.value)}
              style={styles.target}
            >
              <View
                style={[
                  styles.chip,
                  {
                    backgroundColor: isChosen ? colors.chosen : colors.screen,
                    borderColor: isChosen ? colors.action : colors.hairline,
                  },
                ]}
              >
                <Txt kind="small">{option.label}</Txt>
              </View>
            </Pressable>
          );
        })}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  scroll: { flexGrow: 0 },
  row: { flexDirection: 'row', gap: space.s, paddingHorizontal: space.m },
  target: { minHeight: touchSize, justifyContent: 'center' },
  chip: {
    paddingHorizontal: space.m,
    paddingVertical: space.s,
    borderWidth: 1,
    borderRadius: radius.full,
  },
});
