import { Image, type ImageProps } from 'expo-image';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, Switch, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { profileApi, type Me } from '@/features/auth/authApi';
import { displayInitials } from '@/features/auth/profileForm';
import { MainHeader } from '@/navigation/MainHeader';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';

type Props = {
  profile: Me;
  preview: boolean;
  signingOut: boolean;
  bell: ReactNode;
  onRefreshProfile: (profile: Me) => void;
  onSessionExpired: () => void;
  onEdit: () => void;
  onContacts: () => void;
  onHistory: () => void;
  onContactUs: () => void;
  onLogout: () => void;
  onDelete: () => void;
};

export function ProfileScreen({ profile, preview, signingOut, bell, onRefreshProfile, onSessionExpired, onEdit, onContacts, onHistory, onContactUs, onLogout, onDelete }: Props) {
  const { focused, foreground } = useForegroundPolling();
  const query = profileApi.useGetMeQuery(undefined, { skip: preview || !focused || !foreground, refetchOnMountOrArgChange: true });
  const [updateMe, updating] = profileApi.useUpdateMeMutation();
  const [error, setError] = useState<string | null>(null);
  const pending = useRef(false);

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
    else if (query.currentData && !query.isFetching && !query.isError) onRefreshProfile(query.currentData);
  }, [onRefreshProfile, onSessionExpired, query.currentData, query.error, query.isError, query.isFetching]);

  async function toggleNotifications() {
    if (pending.current || signingOut || query.isFetching) return;
    setError(null);
    const notifications_enabled = !profile.notifications_enabled;
    if (preview) {
      onRefreshProfile({ ...profile, notifications_enabled });
      return;
    }
    pending.current = true;
    try {
      onRefreshProfile(await updateMe({ notifications_enabled }).unwrap());
    } catch (failure) {
      if (isUnauthorized(failure)) onSessionExpired();
      else setError('Chưa lưu được tùy chọn thông báo. Hãy thử lại.');
    } finally {
      pending.current = false;
    }
  }

  function confirmLogout() {
    Alert.alert('Đăng xuất FlashHelper?', 'Các phiên FlashHelper của tài khoản sẽ được thu hồi.', [
      { text: 'Quay lại', style: 'cancel' },
      { text: 'Đăng xuất', style: 'destructive', onPress: onLogout },
    ]);
  }

  const disabled = signingOut || updating.isLoading || query.isFetching;

  return (
    <SafeAreaView style={styles.screen} edges={['top', 'left', 'right']}>
      {focused && <StatusBar style="light" />}
      <MainHeader title="Hồ sơ" notificationBell={bell} />
      <ScrollView style={styles.sheet} contentContainerStyle={styles.content}>
        {query.isError ? (
          <View style={styles.state}>
            <Text accessibilityRole="alert" style={styles.hint}>Chưa tải được hồ sơ.</Text>
            <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />
          </View>
        ) : (
          <View style={styles.identity}>
            <View style={styles.avatar}><Text style={styles.initials}>{displayInitials(profile.display_name)}</Text></View>
            <Text accessibilityRole="header" style={styles.name}>{profile.display_name}</Text>
            <Text style={styles.email}>{profile.email}</Text>
            <Pressable accessibilityRole="button" accessibilityLabel="Sửa hồ sơ" disabled={disabled}
              accessibilityState={{ disabled }} onPress={onEdit} style={styles.edit}>
              <Text style={styles.label}>Sửa</Text>
            </Pressable>
          </View>
        )}

        <View style={styles.group}>
          <Text accessibilityRole="header" style={styles.heading}>TỔNG QUAN</Text>
          <ProfileRow title="Danh bạ" subtitle="Những người đã kết nối" icon={require('../../../assets/profile/contacts.svg')} onPress={onContacts} />
          <ProfileRow title="Lịch sử" subtitle="Xem lại lịch sử hỗ trợ" icon={require('../../../assets/profile/history.svg')} onPress={onHistory} />
        </View>

        {!query.isError && (
          <View style={styles.group}>
            <Text accessibilityRole="header" style={styles.heading}>THÔNG BÁO</Text>
            <View style={styles.row}>
              <Pressable accessibilityRole="button" accessibilityLabel="Đổi cài đặt thông báo" disabled={disabled}
                onPress={() => void toggleNotifications()} style={styles.notificationAction}>
                <View style={styles.iconBox}><Image source={require('../../../assets/profile/bell.svg')} style={styles.bellIcon} /></View>
                <View style={styles.copy}>
                  <Text style={styles.label}>Bật thông báo</Text>
                  <Text style={styles.hint}>Nhận cập nhật trong ứng dụng</Text>
                </View>
              </Pressable>
              <Switch
                accessibilityLabel="Bật thông báo"
                accessibilityState={{ busy: updating.isLoading }}
                disabled={disabled}
                onValueChange={() => void toggleNotifications()}
                value={profile.notifications_enabled}
                trackColor={{ false: '#C5C6D0', true: authColors.primary }}
                ios_backgroundColor="#C5C6D0"
                thumbColor={authColors.white}
              />
            </View>
            {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
          </View>
        )}

        <View style={styles.group}>
          <Text accessibilityRole="header" style={styles.heading}>KHÁC</Text>
          <ProfileRow title="Liên hệ chúng tôi" subtitle="Hỗ trợ và hỏi đáp" icon={require('../../../assets/profile/contact.svg')} onPress={onContactUs} />
          <ProfileRow title="Đăng xuất" icon={require('../../../assets/profile/logout.svg')} onPress={confirmLogout} busy={signingOut} />
          <Pressable accessibilityRole="button" disabled={signingOut} onPress={onDelete} style={styles.delete}>
            <Text style={styles.error}>Xóa tài khoản</Text>
          </Pressable>
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

function ProfileRow({ title, subtitle, icon, onPress, busy }: {
  title: string;
  subtitle?: string;
  icon: ImageProps['source'];
  onPress: () => void;
  busy?: boolean;
}) {
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ disabled: busy, busy }} disabled={busy} onPress={onPress} style={styles.row}>
      <View style={styles.iconBox}><Image source={icon} style={subtitle ? styles.icon : styles.logoutIcon} /></View>
      <View style={styles.copy}>
        <Text style={styles.label}>{title}</Text>
        {subtitle && <Text style={styles.hint}>{subtitle}</Text>}
      </View>
      {busy ? <ActivityIndicator color={authColors.primary} /> : <Image source={require('../../../assets/profile/forward.svg')} style={styles.forward} />}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', gap: 20, maxWidth: 560, padding: 20, width: '100%' },
  identity: { alignItems: 'center', gap: 8 },
  avatar: { alignItems: 'center', backgroundColor: '#E7EAFB', borderRadius: 36, height: 72, justifyContent: 'center', width: 72 },
  initials: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 23 },
  name: { color: authColors.ink, fontFamily: authFonts.bold, fontSize: 20, textAlign: 'center' },
  email: { color: '#0768A8', fontFamily: authFonts.regular, fontSize: 14, textAlign: 'center' },
  edit: { alignItems: 'center', borderColor: authColors.darkBlue, borderRadius: 22, borderWidth: 1, justifyContent: 'center', minHeight: 44, minWidth: 74, paddingHorizontal: 14 },
  group: { gap: 5 },
  heading: { color: '#0768A8', fontFamily: authFonts.bold, fontSize: 15, letterSpacing: 0.65, marginBottom: 5 },
  row: { alignItems: 'center', borderBottomColor: authColors.border, borderBottomWidth: StyleSheet.hairlineWidth, flexDirection: 'row', gap: 13, minHeight: 63, paddingVertical: 11 },
  notificationAction: { alignItems: 'center', flex: 1, flexDirection: 'row', gap: 13 },
  iconBox: { alignItems: 'center', justifyContent: 'center', width: 27 },
  icon: { height: 24, width: 24 },
  bellIcon: { height: 24, width: 20.6684 },
  logoutIcon: { height: 25.36, width: 25.53 },
  forward: { height: 24, width: 24.0716 },
  copy: { flex: 1, gap: 3 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 16, lineHeight: 22 },
  hint: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 21 },
  error: { color: authColors.error, fontFamily: authFonts.medium, fontSize: 14, lineHeight: 21 },
  delete: { justifyContent: 'center', minHeight: 44, paddingLeft: 40 },
  state: { gap: 12 },
});
