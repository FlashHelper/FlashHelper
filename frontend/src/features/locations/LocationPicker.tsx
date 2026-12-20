import { ActivityIndicator, FlatList, Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import type { CampusLocation } from './locationsApi';

type Props = {
  visible: boolean;
  items: CampusLocation[];
  selectedId: number | null;
  loading: boolean;
  failed: boolean;
  onClose: () => void;
  onRetry: () => void;
  onSelect: (id: number) => void;
};

export function LocationPicker({ visible, items, selectedId, loading, failed, onClose, onRetry, onSelect }: Props) {
  return (
    <Modal visible={visible} animationType="slide" onRequestClose={onClose} presentationStyle="pageSheet">
      <SafeAreaView style={styles.screen}>
        <View style={styles.header}>
          <Text accessibilityRole="header" style={styles.title}>Chọn địa điểm</Text>
          <Pressable accessibilityRole="button" onPress={onClose} hitSlop={8}>
            <Text style={styles.close}>Đóng</Text>
          </Pressable>
        </View>
        <Text style={styles.text}>Cơ sở Đông Hòa</Text>
        {loading ? (
          <ActivityIndicator accessibilityLabel="Đang tải địa điểm" color={authColors.primary} />
        ) : failed ? (
          <View style={styles.state}>
            <Text accessibilityRole="alert" style={styles.text}>Chưa tải được địa điểm.</Text>
            <PrimaryButton label="Thử lại" onPress={onRetry} dark compact />
          </View>
        ) : (
          <FlatList
            data={items}
            keyExtractor={(item) => String(item.id)}
            ListEmptyComponent={<Text style={styles.text}>Chưa có địa điểm tại cơ sở Đông Hòa.</Text>}
            renderItem={({ item }) => (
              <Pressable
                accessibilityRole="radio"
                accessibilityState={{ checked: selectedId === item.id }}
                onPress={() => onSelect(item.id)}
                style={[styles.row, selectedId === item.id && styles.selected]}
              >
                <Text style={styles.label}>{item.name}</Text>
                {selectedId === item.id && <Text style={styles.label}>✓</Text>}
              </Pressable>
            )}
          />
        )}
      </SafeAreaView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1, gap: 14, padding: 20 },
  header: { alignItems: 'center', flexDirection: 'row', gap: 16, justifyContent: 'space-between' },
  title: { color: authColors.darkBlue, flexShrink: 1, fontFamily: authFonts.bold, fontSize: 24 },
  close: { color: authColors.darkBlue, fontFamily: authFonts.bold, paddingVertical: 10 },
  text: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14 },
  state: { gap: 12 },
  row: { alignItems: 'center', borderBottomColor: authColors.border, borderBottomWidth: StyleSheet.hairlineWidth, flexDirection: 'row', gap: 10, justifyContent: 'space-between', minHeight: 50, paddingHorizontal: 12, paddingVertical: 10 },
  selected: { backgroundColor: '#F3F4FB' },
  label: { color: authColors.darkBlue, flexShrink: 1, fontFamily: authFonts.medium, fontSize: 14 },
});
