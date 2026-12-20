import { StatusBar } from 'expo-status-bar';
import { useEffect, useState, type ReactNode } from 'react';
import { ActivityIndicator, FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import type { RequestHistoryScope } from '@/features/requests/requestsApi';
import { MainHeader } from '@/navigation/MainHeader';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { pointsApi } from './pointsApi';
import { transactionLabel, walletPageSize, walletTransactions, type PointsWallet } from './walletModel';

const numberFormat = new Intl.NumberFormat('vi-VN');
const dateFormat = new Intl.DateTimeFormat('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric' });

type Props = {
  notificationBell: ReactNode;
  previewWallet?: PointsWallet;
  onOpenHistory: (scope: RequestHistoryScope) => void;
  onSessionExpired: () => void;
};

export function PointsWalletScreen({ notificationBell, previewWallet, onOpenHistory, onSessionExpired }: Props) {
  const { focused, foreground } = useForegroundPolling();
  const skip = !!previewWallet || !focused || !foreground;
  const query = pointsApi.useGetWalletInfiniteQuery(undefined, { skip, refetchOnMountOrArgChange: true });
  const [expanded, setExpanded] = useState(false);
  const [previewLimit, setPreviewLimit] = useState(walletPageSize);

  const status = query.error && 'status' in query.error ? query.error.status : undefined;
  const reload = query.isError && (!query.isFetchNextPageError || status === 401 || status === 403);
  const pages = query.currentData?.pages ?? [];
  const wallet = previewWallet ?? (reload ? undefined : pages.at(-1));
  const allLoaded = previewWallet?.transactions.slice(0, previewLimit) ?? (reload ? [] : walletTransactions(pages));
  const items = expanded ? allLoaded : allLoaded.slice(0, walletPageSize);
  const hasMore = previewWallet ? previewLimit < previewWallet.total_transactions : query.hasNextPage;

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [query.error, onSessionExpired]);

  function loadMore() {
    if (!hasMore) return;
    if (previewWallet) setPreviewLimit((limit) => limit + walletPageSize);
    else if (!query.isFetching && !skip) void query.fetchNextPage();
  }

  function toggleHistory() {
    if (!expanded && allLoaded.length <= walletPageSize) loadMore();
    setExpanded(!expanded);
  }

  return (
    <SafeAreaView edges={['top', 'left', 'right']} style={styles.screen}>
      {focused && <StatusBar style="light" />}
      <MainHeader title="Điểm thưởng" notificationBell={notificationBell} />
      <FlatList
        style={styles.sheet}
        contentContainerStyle={styles.content}
        data={items}
        keyExtractor={(item) => String(item.id)}
        onRefresh={skip ? undefined : () => void query.refetch()}
        refreshing={!!query.currentData && query.isFetching && !query.isFetchingNextPage}
        ListHeaderComponent={wallet ? (
          <View style={styles.overview}>
            <View style={styles.balanceCard}>
              <Text style={styles.balanceText}>Số dư điểm thưởng</Text>
              <Text accessibilityRole="header" style={styles.balance}>{numberFormat.format(wallet.balance)} điểm</Text>
              <Text style={styles.balanceText}>Tương đương {numberFormat.format(Math.floor(wallet.balance / wallet.request_cost))} lượt nhờ giúp</Text>
            </View>
            <View style={styles.stats}>
              <Pressable accessibilityRole="button" accessibilityLabel={`${wallet.helped_count} lượt hỗ trợ hoàn thành. Mở lịch sử đã giúp`}
                onPress={() => onOpenHistory('helped')} style={styles.stat}>
                <Text style={styles.statCount}>{numberFormat.format(wallet.helped_count)}</Text>
                <Text style={styles.caption}>Lần đã giúp</Text>
              </Pressable>
              <Pressable accessibilityRole="button" accessibilityLabel={`${wallet.requested_count} lượt đã nhờ. Mở lịch sử đã nhờ`}
                onPress={() => onOpenHistory('requested')} style={styles.stat}>
                <Text style={styles.statCount}>{numberFormat.format(wallet.requested_count)}</Text>
                <Text style={styles.caption}>Lần đã nhờ</Text>
              </Pressable>
            </View>
            <View style={styles.rules}>
              <Text accessibilityRole="header" style={styles.label}>Cách tính điểm</Text>
              <Text style={styles.caption}>• Tạo yêu cầu giữ {wallet.request_cost} điểm.</Text>
              <Text style={styles.caption}>• Người giúp nhận {wallet.request_cost} điểm khi người nhờ xác nhận hoàn thành.</Text>
              <Text style={styles.caption}>• Hủy yêu cầu hoặc hết hạn chờ người nhận sẽ hoàn lại điểm đã giữ.</Text>
            </View>
            <View style={styles.historyHeader}>
              <Text accessibilityRole="header" style={styles.title}>Lịch sử điểm</Text>
              {(expanded || wallet.total_transactions > walletPageSize) && (
                <Pressable accessibilityRole="button" accessibilityState={{ expanded }} onPress={toggleHistory} hitSlop={8}>
                  <Text style={styles.link}>{expanded ? 'Thu gọn' : 'Xem tất cả'}</Text>
                </Pressable>
              )}
            </View>
          </View>
        ) : undefined}
        ListEmptyComponent={reload ? (
          <View style={styles.state}>
            <Text accessibilityRole="alert" style={styles.caption}>Chưa tải được ví điểm thưởng.</Text>
            <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />
          </View>
        ) : !wallet ? <ActivityIndicator accessibilityLabel="Đang tải ví điểm" color={authColors.primary} /> : (
          <Text style={styles.caption}>Chưa có giao dịch điểm.</Text>
        )}
        renderItem={({ item }) => {
          const label = transactionLabel(item);
          const amount = numberFormat.format(Math.abs(item.amount));
          const sign = item.amount < 0 ? '−' : item.amount > 0 ? '+' : '';
          return (
            <View style={styles.transaction}>
              <View style={styles.transactionInfo}>
                <Text style={styles.transactionLabel}>{label}</Text>
                <Text style={styles.caption}>{dateFormat.format(new Date(item.created_at))}</Text>
              </View>
              <Text accessibilityLabel={`${item.amount < 0 ? 'Trừ' : 'Cộng'} ${amount} điểm`}
                style={[styles.amount, item.amount < 0 ? styles.spent : styles.earned]}>{sign}{amount}</Text>
            </View>
          );
        }}
        ListFooterComponent={expanded && hasMore && !reload ? (
          <View style={styles.footer}>
            <PrimaryButton label={query.isFetchNextPageError ? 'Thử tải lại giao dịch' : 'Tải thêm giao dịch'}
              onPress={loadMore} busy={query.isFetchingNextPage} disabled={query.isFetching && !query.isFetchingNextPage} compact />
          </View>
        ) : undefined}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', maxWidth: 560, padding: 24, paddingTop: 20, width: '100%' },
  overview: { gap: 20, marginBottom: 12 },
  balanceCard: { backgroundColor: authColors.darkBlue, borderRadius: 24, gap: 6, padding: 20 },
  balance: { color: authColors.white, fontFamily: authFonts.bold, fontSize: 32, lineHeight: 42 },
  balanceText: { color: '#E1E2FF', fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  stats: { flexDirection: 'row', gap: 12 },
  stat: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, flex: 1, gap: 4, justifyContent: 'center', padding: 16 },
  statCount: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 24, lineHeight: 30 },
  caption: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 13, lineHeight: 19 },
  rules: { backgroundColor: '#F2F3FA', borderRadius: 16, gap: 6, padding: 16 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14, marginBottom: 2 },
  historyHeader: { alignItems: 'center', flexDirection: 'row', gap: 10, justifyContent: 'space-between' },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, lineHeight: 26 },
  link: { color: '#0768A8', fontFamily: authFonts.medium, fontSize: 14 },
  transaction: { alignItems: 'center', borderBottomColor: authColors.border, borderBottomWidth: StyleSheet.hairlineWidth, flexDirection: 'row', gap: 14, justifyContent: 'space-between', minHeight: 65, paddingVertical: 10 },
  transactionInfo: { flex: 1, gap: 3 },
  transactionLabel: { color: authColors.ink, fontFamily: authFonts.medium, fontSize: 14, lineHeight: 21 },
  amount: { fontFamily: authFonts.bold, fontSize: 17 },
  earned: { color: '#207025' },
  spent: { color: '#B33B1B' },
  footer: { marginTop: 16 },
  state: { gap: 12 },
});
