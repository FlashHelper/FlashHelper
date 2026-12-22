import { Image } from 'expo-image';
import { useEffect } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { isUnauthorized } from '@/services/api';
import { useAppSelector } from '@/store/hooks';
import { authColors, authFonts } from '@/ui/authStyles';
import { notificationsApi } from './notificationsApi';

type Props = { onOpen: () => void; onSessionExpired: () => void; previewUnread?: number; tintColor?: string };

export function NotificationBell({ onOpen, onSessionExpired, previewUnread, tintColor }: Props) {
  const { focused, foreground, pollingInterval } = useForegroundPolling();
  const query = notificationsApi.useGetUnreadCountQuery(undefined, {
    skip: previewUnread !== undefined || !focused || !foreground,
    pollingInterval,
    refetchOnMountOrArgChange: true,
  });
  const unread = previewUnread ?? query.data ?? 0;

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [query.error, onSessionExpired]);

  return (
    <Pressable accessibilityRole="button" accessibilityLabel={unread > 0 ? `Thông báo, ${unread} chưa đọc` : 'Thông báo'}
      hitSlop={10} onPress={onOpen} style={styles.button}>
      <Image source={require('../../../assets/home/notifications.svg')} tintColor={tintColor} style={styles.bell} />
      {unread > 0 && <Text style={styles.count}>{unread > 99 ? '99+' : unread}</Text>}
    </Pressable>
  );
}

const selectNotifications = notificationsApi.endpoints.getNotifications.select(undefined);

export function SelectedNotificationBell({ previewUnread }: { previewUnread?: number }) {
  const status = useAppSelector(selectNotifications);
  const unread = previewUnread ?? (status.isError ? 0 : status.data?.pages[0]?.unread_count ?? 0);
  return unread > 0
    ? <View style={styles.selected}>
        <Image source={require('../../../assets/home/notifications.svg')} style={styles.selectedIcon} />
        <View style={styles.selectedDot} />
      </View>
    : <Image source={require('../../../assets/home/notifications.svg')} style={styles.bell} />;
}

const styles = StyleSheet.create({
  button: { alignItems: 'center', justifyContent: 'center', minHeight: 32, minWidth: 34 },
  bell: { height: 24, width: 24 },
  count: { backgroundColor: '#B93A19', borderRadius: 8, color: authColors.white, fontFamily: authFonts.bold, fontSize: 9, minWidth: 15, overflow: 'hidden', paddingHorizontal: 3, position: 'absolute', right: -3, textAlign: 'center', top: 0 },
  selected: { height: 26, width: 26 },
  selectedIcon: { height: 24, left: 0, position: 'absolute', top: 2, width: 24 },
  selectedDot: { backgroundColor: '#F15223', borderRadius: 2, height: 4, position: 'absolute', right: 0, top: 0, width: 4 },
});
