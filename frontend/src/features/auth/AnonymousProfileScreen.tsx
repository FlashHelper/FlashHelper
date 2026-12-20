import { Image } from 'expo-image';
import { useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Switch, Text, TextInput, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { displayInitials, profileUpdate, validateProfileDraft, type ProfileAccount, type ProfileDraft, type ProfileUpdate } from './profileForm';

type AnonymousProfileScreenProps = {
  account: ProfileAccount;
  error: string | null;
  loading: boolean;
  editing?: boolean;
  onSave: (profile: ProfileUpdate) => void;
};

const identityOptions = [
  { value: 'nickname', label: 'Nickname + huy hiệu xác thực', hint: 'Khuyên dùng · không hiện tên thật' },
  { value: 'real_name', label: 'Tên thật', hint: 'Hiện tên thật bạn nhập bên dưới' },
] as const;

export function AnonymousProfileScreen({ account, error, loading, editing = false, onSave }: AnonymousProfileScreenProps) {
  const [draft, setDraft] = useState<ProfileDraft>({
    nickname: account.nickname ?? '',
    realName: account.real_name ?? '',
    displayIdentity: account.display_identity,
    shareApproximateLocation: account.share_approximate_location,
  });
  const [validationError, setValidationError] = useState<string | null>(null);
  const displayName = draft.displayIdentity === 'real_name' ? draft.realName : draft.nickname;

  function submit() {
    const issue = validateProfileDraft(draft);
    setValidationError(issue);
    if (issue === null) onSave(profileUpdate(draft));
  }

  return (
    <SafeAreaView style={styles.screen} edges={editing ? ['left', 'right', 'bottom'] : undefined}>
      <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={styles.content}>
          {!editing && <View style={styles.intro}>
            <Text accessibilityRole="header" style={styles.title}>Tạo hồ sơ</Text>
            <Text style={styles.description}>Bạn có thể giúp và nhờ giúp mà không cần lộ tên thật.</Text>
          </View>}

          <View style={styles.verifiedCard}>
            <View style={styles.flex}>
              <Text style={styles.sectionTitle}>{account.email}</Text>
              {account.is_verified && <Text style={styles.verifiedHint}>Tài khoản HCMUT đã được xác thực</Text>}
            </View>
            {account.is_verified && <Image source={require('../../../assets/onboarding/verified.svg')} style={styles.verifiedIcon} />}
          </View>

          <View style={styles.nicknameRow}>
            <View accessible={false} style={styles.avatar}>
              <Text style={styles.avatarText}>{displayInitials(displayName)}</Text>
            </View>
            <View style={styles.field}>
              <Text style={styles.fieldLabel}>Nickname *</Text>
              <TextInput
                accessibilityLabel="Nickname"
                editable={!loading}
                maxLength={100}
                onChangeText={(nickname) => { setValidationError(null); setDraft({ ...draft, nickname }); }}
                placeholder="Gấu Trúc Xanh"
                placeholderTextColor={authColors.muted}
                style={styles.input}
                value={draft.nickname}
              />
            </View>
          </View>

          <View style={styles.preview}>
            <Text style={styles.hint}>Người khác sẽ thấy:</Text>
            <Text style={styles.previewName}>{displayName.trim() || '—'}</Text>
            {account.is_verified && <Text style={styles.badge}>✓ Email HCMUT</Text>}
          </View>

          <View style={styles.campus}>
            <Text accessibilityRole="header" style={styles.sectionTitle}>Cơ sở thường học</Text>
            <View style={styles.chips}>
              <View accessible accessibilityRole="radio" accessibilityState={{ disabled: true, checked: false }}
                style={[styles.chip, styles.disabledChip]}>
                <Text style={styles.disabledChipText}>Lý Thường Kiệt</Text>
              </View>
              <View accessible accessibilityRole="radio" accessibilityState={{ checked: true }} style={[styles.chip, styles.selectedChip]}>
                <Text style={styles.selectedChipText}>Dĩ An</Text>
              </View>
            </View>
          </View>

          <Text accessibilityRole="header" style={styles.sectionTitle}>Hiển thị danh tính</Text>
          <View accessibilityRole="radiogroup" style={styles.radioGroup}>
            {identityOptions.map(({ value, label, hint }) => {
              const selected = draft.displayIdentity === value;
              return (
                <Pressable key={value} accessibilityRole="radio" accessibilityState={{ checked: selected, disabled: loading }} disabled={loading}
                  onPress={() => { setValidationError(null); setDraft({ ...draft, displayIdentity: value }); }}
                  style={[styles.radioRow, value === 'nickname' && styles.radioDivider]}>
                  <View style={styles.flex}>
                    <Text style={styles.radioLabel}>{label}</Text>
                    <Text style={styles.hint}>{hint}</Text>
                  </View>
                  <View style={[styles.radio, selected && styles.radioOn]} />
                </Pressable>
              );
            })}
            {draft.displayIdentity === 'real_name' && (
              <View style={[styles.field, styles.realNameField]}>
                <Text style={styles.fieldLabel}>Tên thật *</Text>
                <TextInput
                  accessibilityLabel="Tên thật"
                  editable={!loading}
                  autoCapitalize="words"
                  maxLength={200}
                  onChangeText={(realName) => { setValidationError(null); setDraft({ ...draft, realName }); }}
                  style={styles.input}
                  value={draft.realName}
                />
              </View>
            )}
          </View>

          <View style={styles.locationCard}>
            <View style={styles.flex}>
              <Text style={styles.sectionTitle}>Chia sẻ vị trí gần đúng</Text>
              <Text style={styles.hint}>Dùng địa điểm bạn chọn khi bật sẵn sàng giúp.</Text>
            </View>
            <Switch
              accessibilityLabel="Chia sẻ vị trí gần đúng"
              disabled={loading}
              value={draft.shareApproximateLocation}
              onValueChange={(shareApproximateLocation) => setDraft({ ...draft, shareApproximateLocation })}
              trackColor={{ false: '#C5C6D0', true: authColors.primary }}
              ios_backgroundColor="#C5C6D0"
              thumbColor={authColors.white}
            />
          </View>

          {(validationError || error) && <Text accessibilityRole="alert" style={styles.error}>{validationError || error}</Text>}
          <PrimaryButton label={editing ? 'Lưu thay đổi' : 'Hoàn tất'} busy={loading} onPress={submit} />
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1 },
  content: { alignSelf: 'center', gap: 18, maxWidth: 480, paddingBottom: 40, paddingHorizontal: 30, paddingTop: 40, width: '100%' },
  intro: { gap: 6 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 22, letterSpacing: -0.4, lineHeight: 32 },
  description: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, letterSpacing: -0.3, lineHeight: 24 },
  flex: { flex: 1 },
  verifiedCard: { alignItems: 'center', backgroundColor: '#E5F4E4', borderRadius: 16, flexDirection: 'row', gap: 12, paddingHorizontal: 16, paddingVertical: 14 },
  verifiedHint: { color: '#3D5A45', fontFamily: authFonts.regular, fontSize: 12, lineHeight: 17 },
  verifiedIcon: { height: 24, width: 24 },
  nicknameRow: { alignItems: 'center', flexDirection: 'row', gap: 14 },
  avatar: { alignItems: 'center', backgroundColor: '#E7EAFB', borderRadius: 32, height: 64, justifyContent: 'center', width: 64 },
  avatarText: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, letterSpacing: -0.4, lineHeight: 28 },
  field: { flex: 1, gap: 6 },
  fieldLabel: { color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 12, letterSpacing: -0.3, lineHeight: 24 },
  input: { borderColor: '#C9CBFF', borderRadius: 14, borderWidth: 1, color: authColors.darkBlue, fontFamily: authFonts.regular, fontSize: 14, minHeight: 50, paddingHorizontal: 14, paddingVertical: 10 },
  preview: { alignItems: 'center', flexDirection: 'row', flexWrap: 'wrap', gap: 8, minHeight: 30 },
  previewName: { color: authColors.darkBlue, flexShrink: 1, fontFamily: authFonts.bold, fontSize: 12, letterSpacing: -0.3 },
  badge: { backgroundColor: '#E6F2FC', borderRadius: 10, color: '#0768A8', fontFamily: authFonts.medium, fontSize: 12, overflow: 'hidden', paddingHorizontal: 8, paddingVertical: 6 },
  sectionTitle: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14, letterSpacing: -0.3, lineHeight: 24 },
  campus: { gap: 10 },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  chip: { borderRadius: 10, borderWidth: 1, paddingHorizontal: 14, paddingVertical: 5 },
  disabledChip: { borderColor: '#969696' },
  disabledChipText: { color: '#686868', fontFamily: authFonts.medium, fontSize: 12, lineHeight: 24 },
  selectedChip: { backgroundColor: '#FD6B22', borderColor: '#FD6B22' },
  selectedChipText: { color: '#321308', fontFamily: authFonts.paragraphBold, fontSize: 12, lineHeight: 24 },
  radioGroup: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, paddingHorizontal: 16, paddingVertical: 4 },
  radioRow: { alignItems: 'center', flexDirection: 'row', gap: 12, minHeight: 62, paddingVertical: 12 },
  radioDivider: { borderBottomColor: authColors.border, borderBottomWidth: 1 },
  radioLabel: { color: authColors.ink, fontFamily: authFonts.medium, fontSize: 14, letterSpacing: -0.3, lineHeight: 24 },
  hint: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 12, lineHeight: 17 },
  radio: { backgroundColor: authColors.white, borderColor: '#C5C6D7', borderRadius: 10, borderWidth: 2, height: 20, width: 20 },
  radioOn: { borderColor: authColors.primary, borderWidth: 6 },
  realNameField: { marginBottom: 12 },
  locationCard: { alignItems: 'center', backgroundColor: '#F3F4FB', borderRadius: 16, flexDirection: 'row', gap: 12, paddingHorizontal: 16, paddingVertical: 14 },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
});
