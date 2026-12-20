import { Alert, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import type { DeletionFailure } from './accountActions';

type Props = {
  preview: boolean;
  busy: boolean;
  failure: DeletionFailure | null;
  onDelete: () => void;
  onRequests: () => void;
  onSupport: () => void;
};

export function DeleteAccountScreen({ preview, busy, failure, onDelete, onRequests, onSupport }: Props) {
  function confirm() {
    Alert.alert(preview ? 'Kết thúc phiên xem thử?' : 'Xác nhận xóa tài khoản?',
      preview ? 'Dữ liệu mẫu của phiên này sẽ được dọn.' : 'Sau khi xác thực lại Google thành công, tài khoản FlashHelper sẽ bị xóa nếu không còn yêu cầu hoạt động. Bạn không thể khôi phục tài khoản hoặc điểm cũ.', [
        { text: 'Quay lại', style: 'cancel' },
        { text: preview ? 'Kết thúc' : 'Xác thực và xóa', style: 'destructive', onPress: onDelete },
      ]);
  }

  return (
    <SafeAreaView edges={['bottom', 'left', 'right']} style={styles.screen}>
      <ScrollView contentContainerStyle={styles.content}>
        <Text accessibilityRole="header" style={styles.title}>{preview ? 'Xem thử xóa tài khoản' : 'Xóa tài khoản FlashHelper'}</Text>
        <Text style={styles.text}>{preview
          ? 'Phiên xem thử chỉ chứa dữ liệu mẫu. Thao tác này sẽ đưa bạn về màn hình đăng nhập.'
          : 'Bạn cần xác thực lại bằng chính tài khoản Google HCMUT đã dùng để đăng nhập.'}</Text>
        {!preview && (
          <Text style={styles.text}>Khi tài khoản bị xóa, các phiên đăng nhập bị thu hồi và thông tin hồ sơ bị gỡ. Điểm còn lại bị đóng băng. Một số bản ghi nghiệp vụ vẫn được lưu theo chính sách của FlashHelper.</Text>
        )}
        {failure === 'active_requests' ? (
          <View style={styles.card}>
            <Text accessibilityRole="alert" style={styles.error}>Bạn còn yêu cầu đang hoạt động. Hoàn tất hoặc kết thúc các yêu cầu trước khi xóa tài khoản.</Text>
            <PrimaryButton label="Xem yêu cầu" onPress={onRequests} dark compact />
            <Pressable accessibilityRole="button" onPress={onSupport} style={styles.linkRow}>
              <Text style={styles.link}>Liên hệ hỗ trợ</Text>
            </Pressable>
          </View>
        ) : failure === 'reauthentication' || failure === 'unknown' ? (
          <Text accessibilityRole="alert" style={styles.error}>{failure === 'reauthentication'
            ? 'Chọn đúng tài khoản Google HCMUT đang dùng và xác thực lại.'
            : 'Chưa xác nhận được việc xóa tài khoản. Kiểm tra kết nối hoặc thử xác thực lại.'}</Text>
        ) : null}
        <PrimaryButton label={preview ? 'Kết thúc phiên xem thử' : 'Xác thực Google và xóa tài khoản'} busy={busy} onPress={confirm} danger />
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1 },
  content: { alignSelf: 'center', gap: 18, maxWidth: 540, padding: 24, width: '100%' },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 23, lineHeight: 31 },
  text: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 15, lineHeight: 23 },
  card: { backgroundColor: '#F8F2F2', borderRadius: 16, gap: 14, padding: 16 },
  error: { color: authColors.error, fontFamily: authFonts.medium, fontSize: 14, lineHeight: 21 },
  linkRow: { alignItems: 'center', justifyContent: 'center', minHeight: 44 },
  link: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
});
