import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, SectionList, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestListCard } from './RequestListCard';
import { requestHistorySections } from './requestHistory';
import { requestsApi, type HelpRequest, type RequestHistoryScope } from './requestsApi';

const tabs: { value: RequestHistoryScope; label: string }[] = [
  { value: 'requested', label: 'Đã nhờ' },
  { value: 'helped', label: 'Đã giúp' },
];

type Props = {
  initialScope: RequestHistoryScope;
  previewRequested?: HelpRequest[];
  previewHelped?: HelpRequest[];
  onOpen: (id: number) => void;
  onSessionExpired: () => void;
};

export function RequestHistoryScreen({ initialScope, previewRequested, previewHelped, onOpen, onSessionExpired }: Props) {
  const { focused, foreground } = useForegroundPolling();
  const [scope, setScope] = useState(initialScope);
  const preview = previewRequested !== undefined;
  const skip = preview || !focused || !foreground;
  const query = requestsApi.useGetMyRequestsInfiniteQuery(scope, { skip, refetchOnMountOrArgChange: true });
  const status = query.error && 'status' in query.error ? query.error.status : undefined;
  const changed = apiErrorCode(query.error) === 'QUERY_CHANGED';
  const reload = query.isError && (!query.isFetchNextPageError || changed || status === 401 || status === 403);

  const samples = scope === 'requested' ? previewRequested : previewHelped;
  const items = samples ?? (reload ? [] : query.currentData?.pages.flatMap(({ items }) => items) ?? []);
  const sections = requestHistorySections(items);
  const total = samples?.length ?? (reload ? undefined : query.currentData?.pages[0]?.total);

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [query.error, onSessionExpired]);

  return (
    <SafeAreaView edges={['bottom', 'left', 'right']} style={styles.screen}>
      <View style={styles.sheet}>
        <View accessibilityRole="tablist" style={styles.tabs}>
          {tabs.map(({ label, value }) => {
            const selected = scope === value;
            return (
              <Pressable key={value} accessibilityRole="tab" accessibilityState={{ selected }}
                onPress={() => setScope(value)} style={[styles.tab, selected && styles.activeTab]}>
                <Text style={[styles.tabLabel, selected && styles.activeLabel]}>{label}{selected && total !== undefined ? ` (${total})` : ''}</Text>
              </Pressable>
            );
          })}
        </View>
        <SectionList
          key={scope}
          sections={sections}
          contentContainerStyle={styles.content}
          stickySectionHeadersEnabled={false}
          keyExtractor={(item) => String(item.id)}
          onRefresh={skip ? undefined : () => void query.refetch()}
          refreshing={!!query.currentData && query.isFetching && !query.isFetchingNextPage}
          renderSectionHeader={({ section }) => <Text accessibilityRole="header" style={styles.month}>{section.title}</Text>}
          renderItem={({ item }) => (
            <View style={styles.card}>
              <RequestListCard request={item} scope={scope} onOpen={() => onOpen(item.id)} />
            </View>
          )}
          ListEmptyComponent={reload ? (
            <View style={styles.state}>
              <Text accessibilityRole="alert" style={styles.hint}>{changed ? 'Danh sách vừa thay đổi. Hãy tải lại.' : 'Chưa tải được lịch sử yêu cầu.'}</Text>
              <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />
            </View>
          ) : !preview && !query.currentData ? <ActivityIndicator accessibilityLabel="Đang tải lịch sử yêu cầu" color={authColors.primary} /> : (
            <Text style={styles.hint}>{scope === 'requested' ? 'Bạn chưa tạo yêu cầu nào.' : 'Bạn chưa có lượt hỗ trợ nào trong lịch sử.'}</Text>
          )}
          ListFooterComponent={query.hasNextPage && !reload ? (
            <PrimaryButton label={query.isFetchNextPageError ? 'Thử tải lại yêu cầu' : 'Tải thêm yêu cầu'} onPress={() => void query.fetchNextPage()}
              busy={query.isFetchingNextPage} disabled={query.isFetching && !query.isFetchingNextPage} compact />
          ) : undefined}
        />
      </View>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  tabs: { alignSelf: 'center', backgroundColor: '#F2F3FA', borderRadius: 16, flexDirection: 'row', marginTop: 20, maxWidth: 512, padding: 4, width: '88%' },
  tab: { alignItems: 'center', borderRadius: 12, flex: 1, justifyContent: 'center', minHeight: 44, paddingHorizontal: 6 },
  activeTab: { backgroundColor: authColors.darkBlue },
  tabLabel: { color: authColors.muted, fontFamily: authFonts.bold, fontSize: 14, textAlign: 'center' },
  activeLabel: { color: authColors.white },
  content: { alignSelf: 'center', maxWidth: 560, padding: 24, width: '100%' },
  month: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, lineHeight: 26, marginBottom: 16 },
  card: { marginBottom: 18 },
  state: { gap: 10 },
  hint: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
});
