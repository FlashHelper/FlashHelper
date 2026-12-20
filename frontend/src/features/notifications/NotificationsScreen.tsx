import { useFocusEffect } from '@react-navigation/native';
import { Image } from 'expo-image';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Pressable, SectionList, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { chatPeer } from '@/features/requests/requestProgress';
import { requestsApi, type HelpRequest } from '@/features/requests/requestsApi';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { useAppDispatch } from '@/store/hooks';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { notificationSections, unreadNotificationIds } from './notificationList';
import { notificationsApi, type AppNotification, type NotificationType } from './notificationsApi';

const pin = { image: require('../../../assets/requester/catalogPin.svg'), color: '#E4F1FB' };
const check = { image: require('../../../assets/communications/check.svg'), color: '#E3F1E1' };
const chat = { image: require('../../../assets/communications/message.svg'), color: '#E6E8FA' };
const star = { image: require('../../../assets/communications/star.svg'), color: '#FCF1D8' };
const icons: Record<NotificationType, typeof pin> = {
  nearby_request: pin,
  request_accepted: check,
  new_message: chat,
  helper_done: check,
  request_completed: check,
  points_received: star,
  request_cancelled: pin,
  helper_withdrew: pin,
  report_updated: chat,
};
const timeFormat = new Intl.DateTimeFormat('vi-VN', { hour: '2-digit', minute: '2-digit' });
const dateFormat = new Intl.DateTimeFormat('vi-VN', { month: '2-digit', day: '2-digit', year: 'numeric' });

type Props = {
  signedInId: number;
  previewItems?: AppNotification[];
  previewRequests?: HelpRequest[];
  onPreviewMarkRead: (ids: number[]) => void;
  onOpenRequest: (requestId: number, openChat: boolean) => void;
  onSessionExpired: () => void;
};

export function NotificationsScreen({ signedInId, previewItems, previewRequests, onPreviewMarkRead, onOpenRequest, onSessionExpired }: Props) {
  const dispatch = useAppDispatch();
  const { focused, foreground, pollingInterval } = useForegroundPolling();
  const preview = previewItems !== undefined;
  const query = notificationsApi.useGetNotificationsInfiniteQuery(undefined, {
    skip: preview || !focused || !foreground,
    refetchOnMountOrArgChange: true,
    pollingInterval,
  });
  const [markRead, marking] = notificationsApi.useMarkNotificationsReadMutation();
  const [openingId, setOpeningId] = useState<number>();
  const [error, setError] = useState<string | null>(null);
  const opening = useRef(false);
  const writing = useRef(false);
  const visible = useRef(false);

  const status = query.error && 'status' in query.error ? query.error.status : undefined;
  const reload = query.isError && (!query.isFetchNextPageError || status === 401 || status === 403);
  const items = previewItems ?? (reload ? [] : query.currentData?.pages.flatMap((page) => page.items) ?? []);
  const sections = notificationSections(items);
  const unreadIds = unreadNotificationIds(sections.flatMap(({ data }) => data));
  const unreadCount = preview ? unreadIds.length : reload ? undefined : query.currentData?.pages[0]?.unread_count;

  useFocusEffect(useCallback(() => {
    visible.current = true;
    return () => { visible.current = false; };
  }, []));

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [query.error, onSessionExpired]);

  async function mark(ids: number[]) {
    if (ids.length === 0 || writing.current) return;
    setError(null);
    if (preview) {
      onPreviewMarkRead(ids);
      return;
    }
    writing.current = true;
    try {
      await markRead(ids).unwrap();
    } catch (failure) {
      if (isUnauthorized(failure)) onSessionExpired();
      else setError('Chưa đánh dấu được thông báo. Hãy thử lại.');
    } finally {
      writing.current = false;
    }
  }

  async function open(item: AppNotification) {
    const requestId = item.request_id;
    if (requestId === null || opening.current) return;
    opening.current = true;
    setOpeningId(item.id);
    setError(null);
    try {
      const request = preview ? previewRequests?.find(({ id }) => id === requestId) : await dispatch(
        requestsApi.endpoints.getRequest.initiate(requestId, { forceRefetch: true, subscribe: false }),
      ).unwrap();
      if (!visible.current) return;
      const participant = request && (request.requester.id === signedInId || request.helper?.id === signedInId);
      const publicRequest = request?.status === 'open' && Date.parse(request.expires_at) > Date.now();
      if (!request || (preview && !publicRequest && !participant)) {
        setError('Yêu cầu liên quan hiện không còn xem được.');
        return;
      }
      if (item.read_at === null) void mark([item.id]);
      onOpenRequest(requestId, item.type === 'new_message' && chatPeer(request, signedInId) !== null);
    } catch (failure) {
      if (isUnauthorized(failure)) onSessionExpired();
      else if (visible.current) setError(apiErrorCode(failure) === 'REQUEST_CHANGED'
        ? 'Yêu cầu vừa thay đổi. Hãy mở lại thông báo.'
        : 'Chưa mở được yêu cầu. Yêu cầu có thể đã hết hạn hoặc bạn không còn quyền xem.');
    } finally {
      opening.current = false;
      setOpeningId(undefined);
    }
  }

  return (
    <SafeAreaView style={styles.safe} edges={['bottom', 'left', 'right']}>
      <SectionList
        style={styles.sheet}
        contentContainerStyle={styles.content}
        sections={sections}
        keyExtractor={(item) => String(item.id)}
        stickySectionHeadersEnabled={false}
        onRefresh={preview ? undefined : () => void query.refetch()}
        refreshing={!preview && !!query.currentData && query.isFetching && !query.isFetchingNextPage}
        ListHeaderComponent={(
          <View style={styles.top}>
            <View style={styles.actions}>
              {unreadCount !== undefined && <Text style={styles.count}>{unreadCount} chưa đọc</Text>}
              <Pressable accessibilityRole="button" accessibilityState={{ disabled: unreadIds.length === 0 || marking.isLoading, busy: marking.isLoading }}
                disabled={unreadIds.length === 0 || marking.isLoading} hitSlop={8} onPress={() => void mark(unreadIds)} style={styles.mark}>
                {marking.isLoading ? <ActivityIndicator color={authColors.primary} /> : (
                  <Text style={[styles.link, unreadIds.length === 0 && styles.muted]}>Đánh dấu đã đọc</Text>
                )}
              </Pressable>
            </View>
            {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
          </View>
        )}
        ListEmptyComponent={query.isLoading ? <ActivityIndicator accessibilityLabel="Đang tải thông báo" color={authColors.primary} /> : reload ? (
          <View style={styles.state}>
            <Text accessibilityRole="alert" style={styles.body}>Chưa tải được thông báo.</Text>
            <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />
          </View>
        ) : <Text style={styles.body}>Bạn chưa có thông báo.</Text>}
        renderSectionHeader={({ section }) => <Text accessibilityRole="header" style={styles.heading}>{section.title}</Text>}
        renderItem={({ item, section }) => {
          const unread = item.read_at === null;
          const icon = icons[item.type] ?? pin;
          const time = (section.key === 'today' ? timeFormat : dateFormat).format(new Date(item.created_at));
          const link = item.request_id !== null;
          return (
            <Pressable accessibilityRole={link ? 'button' : 'text'} accessibilityState={{ disabled: link && openingId !== undefined, busy: openingId === item.id }}
              accessibilityLabel={`${item.title}, ${unread ? 'chưa đọc' : 'đã đọc'}, ${time}${item.body ? `, ${item.body}` : ''}`}
              disabled={!link || openingId !== undefined} onPress={() => void open(item)} style={[styles.card, unread && styles.unread]}>
              <View style={[styles.iconCircle, { backgroundColor: icon.color }]}><Image source={icon.image} style={styles.icon} /></View>
              <View style={styles.copy}>
                <View style={styles.itemHeader}>
                  <Text style={styles.title}>{item.title}</Text>
                  <Text style={styles.time}>{time}</Text>
                  {unread && <Image source={require('../../../assets/communications/unreadDot.svg')} style={styles.dot} />}
                </View>
                {!!item.body && <Text style={styles.body}>{item.body}</Text>}
              </View>
              {openingId === item.id && <ActivityIndicator accessibilityLabel="Đang mở yêu cầu" color={authColors.primary} />}
            </Pressable>
          );
        }}
        ListFooterComponent={query.hasNextPage && !reload ? (
          <PrimaryButton label={query.isFetchNextPageError ? 'Thử tải lại' : 'Tải thêm thông báo'} onPress={() => void query.fetchNextPage()}
            disabled={query.isFetching && !query.isFetchingNextPage} busy={query.isFetchingNextPage} compact />
        ) : undefined}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', maxWidth: 560, padding: 24, width: '100%' },
  top: { gap: 8, marginBottom: 8 },
  actions: { alignItems: 'center', flexDirection: 'row', gap: 10, justifyContent: 'space-between' },
  count: { color: authColors.muted, fontFamily: authFonts.medium, fontSize: 13 },
  mark: { marginLeft: 'auto' },
  link: { color: '#0766A4', fontFamily: authFonts.medium, fontSize: 14 },
  muted: { color: authColors.muted },
  heading: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, marginBottom: 14, marginTop: 10 },
  card: { alignItems: 'flex-start', borderColor: authColors.border, borderRadius: 16, borderWidth: 1, flexDirection: 'row', gap: 12, marginBottom: 16, padding: 14 },
  unread: { backgroundColor: '#F2F3FA', borderColor: '#F2F3FA' },
  iconCircle: { alignItems: 'center', borderRadius: 20, height: 40, justifyContent: 'center', width: 40 },
  icon: { height: 20, width: 20 },
  dot: { height: 8, width: 8 },
  copy: { flex: 1, gap: 4 },
  itemHeader: { alignItems: 'center', flexDirection: 'row', gap: 6 },
  title: { color: authColors.darkBlue, flex: 1, fontFamily: authFonts.bold, fontSize: 14, lineHeight: 20 },
  time: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 11 },
  body: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
  state: { gap: 10 },
});
