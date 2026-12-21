import { useIsFocused } from '@react-navigation/native';
import { Image } from 'expo-image';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useState, type ReactNode } from 'react';
import { ActivityIndicator, FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { MainHeader } from '@/navigation/MainHeader';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestListCard } from './RequestListCard';
import { requestsApi, type HelpRequest, type MyRequestsFilter, type RequestHistoryScope } from './requestsApi';

const filters: { value: MyRequestsFilter; label: string }[] = [
  { value: 'requested', label: 'Đã nhờ' },
  { value: 'in_progress', label: 'Đang giúp' },
  { value: 'awaiting_confirmation', label: 'Chờ xác nhận' },
];

type Props = {
  notificationBell: ReactNode;
  previewItems?: HelpRequest[];
  previewHelping?: HelpRequest[];
  onOpen: (id: number) => void;
  onCreate: () => void;
  onOpenHistory: (scope: RequestHistoryScope) => void;
  onSessionExpired: () => void;
};

export function MyRequestsScreen({ notificationBell, previewItems, previewHelping, onOpen, onCreate, onOpenHistory, onSessionExpired }: Props) {
  const focused = useIsFocused();
  const [filter, setFilter] = useState<MyRequestsFilter>('requested');
  const query = requestsApi.useGetMyRequestsInfiniteQuery(filter, {
    skip: previewItems !== undefined || !focused,
    refetchOnMountOrArgChange: true,
  });
  const reload = query.isError && (!query.isFetchNextPageError || apiErrorCode(query.error) === 'QUERY_CHANGED');
  const byId = new Map(query.currentData?.pages.flatMap((page) => page.items.map((item) => [item.id, item] as const)));
  const samples = filter === 'requested' ? previewItems : previewHelping?.filter((item) => item.status === filter);
  const items = samples ?? (reload ? [] : [...byId.values()]);
  const total = samples?.length ?? query.currentData?.pages[0]?.total;

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [query.error, onSessionExpired]);

  return (
    <SafeAreaView style={styles.screen} edges={['top', 'left', 'right']}>
      {focused && <StatusBar style="light" />}
      <MainHeader title="Yêu cầu" notificationBell={notificationBell} />
      <FlatList
        style={styles.sheet}
        contentContainerStyle={styles.content}
        data={items}
        keyExtractor={(item) => String(item.id)}
        onRefresh={previewItems ? undefined : () => void query.refetch()}
        refreshing={Boolean(query.currentData) && query.isFetching && !query.isFetchingNextPage}
        ListHeaderComponent={(
          <View style={styles.heading}>
            <View accessibilityRole="radiogroup" style={styles.filters}>
              {filters.map(({ value, label }) => (
                <Pressable accessibilityRole="radio" accessibilityState={{ checked: filter === value }} key={value}
                  onPress={() => setFilter(value)} style={[styles.filter, filter === value && styles.activeFilter]}>
                  <Text style={[styles.filterLabel, filter === value && styles.activeFilterLabel]}>{label}</Text>
                </Pressable>
              ))}
            </View>
            <View style={styles.row}>
              <Text accessibilityRole="header" style={styles.title}>Yêu cầu của bạn</Text>
              <Pressable accessibilityRole="button" hitSlop={8} onPress={() => onOpenHistory(filter === 'requested' ? 'requested' : 'helped')}>
                <Text style={styles.link}>Lịch sử →</Text>
              </Pressable>
            </View>
            {total !== undefined && !reload && <Text style={styles.body}>{total} yêu cầu</Text>}
            <Image source={require('../../../assets/requester/listDivider.svg')} style={styles.divider} />
          </View>
        )}
        ListEmptyComponent={query.isFetching && !query.currentData ? <ActivityIndicator color={authColors.primary} /> : reload ? (
          <View style={styles.state}>
            <Text accessibilityRole="alert" style={styles.body}>
              {apiErrorCode(query.error) === 'QUERY_CHANGED' ? 'Danh sách vừa thay đổi. Hãy tải lại.' : 'Chưa tải được yêu cầu của bạn.'}
            </Text>
            <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />
          </View>
        ) : <Text style={styles.body}>{filter === 'requested' ? 'Bạn chưa tạo yêu cầu nào.' : 'Bạn chưa có yêu cầu ở trạng thái này.'}</Text>}
        renderItem={({ item }) => <RequestListCard request={item} scope={filter === 'requested' ? 'requested' : 'helped'} onOpen={() => onOpen(item.id)} />}
        ListFooterComponent={query.hasNextPage && !reload ? (
          <PrimaryButton label={query.isFetchNextPageError ? 'Thử tải thêm' : 'Tải thêm'} onPress={() => void query.fetchNextPage()}
            disabled={query.isFetching && !query.isFetchingNextPage} busy={query.isFetchingNextPage} compact />
        ) : undefined}
      />
      <View style={styles.create}><PrimaryButton label="Tạo yêu cầu mới" onPress={onCreate} dark compact /></View>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', gap: 20, maxWidth: 560, padding: 24, width: '100%' },
  heading: { gap: 20, overflow: 'hidden' },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18 },
  row: { alignItems: 'center', flexDirection: 'row', gap: 8, justifyContent: 'space-between' },
  filters: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  filter: { borderColor: authColors.border, borderRadius: 10, borderWidth: 1, paddingHorizontal: 10, paddingVertical: 8 },
  filterLabel: { color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 13 },
  activeFilter: { backgroundColor: authColors.darkBlue, borderColor: authColors.darkBlue },
  activeFilterLabel: { color: authColors.white },
  divider: { height: 1, width: 375 },
  body: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  link: { color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 14 },
  state: { gap: 12 },
  create: { backgroundColor: authColors.white, paddingHorizontal: 24, paddingVertical: 8 },
});
