import { Pressable, StyleSheet, Text, View } from 'react-native';

import { authFonts } from '@/ui/authStyles';
import { categories, type Category } from './requestDraft';

type Props =
  | { includeAll: true; selected?: Category; onSelect: (value?: Category) => void }
  | { includeAll?: false; selected: Category; onSelect: (value: Category) => void };

export function CategoryChips(props: Props) {
  const options = props.includeAll ? [{ value: undefined, label: 'Tất cả' }, ...categories] : categories;

  return (
    <View accessibilityRole="radiogroup" style={styles.row}>
      {options.map(({ value, label }) => {
        const selected = props.selected === value;
        return (
          <Pressable
            key={label}
            accessibilityRole="radio"
            accessibilityState={{ checked: selected }}
            onPress={() => {
              if (props.includeAll) props.onSelect(value);
              else if (value !== undefined) props.onSelect(value);
            }}
            style={[styles.chip, selected && styles.selected]}
          >
            <Text style={[styles.label, selected && styles.selectedLabel]}>{label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  chip: { borderColor: '#8C8C99', borderRadius: 10, borderWidth: 1, paddingHorizontal: 14, paddingVertical: 5 },
  selected: { backgroundColor: '#FD6B22', borderColor: '#FD6B22' },
  label: { color: '#64646E', fontFamily: authFonts.medium, fontSize: 12, letterSpacing: -0.3, lineHeight: 24 },
  selectedLabel: { color: '#241005', fontFamily: authFonts.paragraphBold },
});
