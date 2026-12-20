import { useEffect } from 'react';
import { ActivityIndicator, FlatList, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { displayInitials } from '@/features/auth/profileForm';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { contactsApi, type Contact } from './contactsApi';

const decimal = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 1 });

export function ContactsScreen({ previewContacts, onSessionExpired }: { previewContacts?: Contact[]; onSessionExpired: () => void }) {
  const { focused, foreground } = useForegroundPolling();
  const skip = previewContacts !== undefined || !focused || !foreground;
  const query = contactsApi.useGetContactsInfiniteQuery(undefined, { skip, refetchOnMountOrArgChange: true });
  const status = query.error && 'status' in query.error ? query.error.status : undefined;
  const reload = query.isError && (!query.isFetchNextPageError || status === 401 || status === 403);
  const contacts = previewContacts ?? (reload ? [] : [...new Map(query.currentData?.pages.flatMap((page) => (
    page.items.map((person) => [person.id, person] as const)
  ))).values()]);

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [onSessionExpired, query.error]);

  return (
    <SafeAreaView style={styles.screen} edges={['left', 'right', 'bottom']}>
      <FlatList style={styles.sheet} contentContainerStyle={styles.content} data={contacts}
        keyExtractor={(item) => String(item.id)} onRefresh={skip ? undefined : () => void query.refetch()}
        refreshing={!!query.currentData && query.isFetching && !query.isFetchingNextPage}
        ListEmptyComponent={reload ? (
          <View style={styles.state}>
            <Text accessibilityRole="alert" style={styles.detail}>Chưa tải được danh bạ.</Text>
            <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />
          </View>
        ) : query.isFetching && !query.currentData ? <ActivityIndicator accessibilityLabel="Đang tải danh bạ" color={authColors.primary} /> : (
          <Text style={styles.detail}>Những người từng tham gia yêu cầu đã được nhận sẽ xuất hiện tại đây.</Text>
        )}
        renderItem={({ item }) => (
          <View style={styles.contact}>
            <View style={styles.avatar}><Text style={styles.name}>{displayInitials(item.display_name)}</Text></View>
            <View style={styles.details}>
              <Text style={styles.name}>{item.display_name}</Text>
              {item.is_verified && <Text style={styles.verified}>✓ Email HCMUT</Text>}
              {item.rating_average !== null && item.rating_count > 0 && (
                <Text style={styles.detail}>{decimal.format(item.rating_average)}/5 · {item.rating_count} đánh giá</Text>
              )}
            </View>
          </View>
        )}
        ListFooterComponent={query.hasNextPage && !reload ? (
          <PrimaryButton label={query.isFetchNextPageError ? 'Thử tải lại danh bạ' : 'Tải thêm'}
            onPress={() => void query.fetchNextPage()} busy={query.isFetchingNextPage} disabled={query.isFetching && !query.isFetchingNextPage} compact />
        ) : undefined}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 36, borderTopRightRadius: 36, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', gap: 14, maxWidth: 560, padding: 24, width: '100%' },
  state: { gap: 12 },
  contact: { alignItems: 'center', borderColor: authColors.border, borderRadius: 16, borderWidth: 1, flexDirection: 'row', gap: 14, padding: 14 },
  avatar: { alignItems: 'center', backgroundColor: '#EBEDFB', borderRadius: 23, height: 46, justifyContent: 'center', width: 46 },
  details: { flex: 1, gap: 3 },
  name: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 16, lineHeight: 22 },
  verified: { color: '#0768A8', fontFamily: authFonts.medium, fontSize: 13, lineHeight: 18 },
  detail: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 21 },
});
