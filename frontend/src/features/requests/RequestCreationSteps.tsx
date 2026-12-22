import { Image } from 'expo-image';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View, type TextInputProps } from 'react-native';

import type { CampusLocation } from '@/features/locations/locationsApi';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { categories, cleanRequestText, type CreateRequest } from './requestDraft';

const searchKey = (text: string) => text.toLocaleLowerCase('vi-VN').normalize('NFD').replace(/\p{Mark}/gu, '').replace(/đ/g, 'd');

type LocationStepProps = {
  items: CampusLocation[];
  initialId: number | null;
  initialDetails: string;
  loading: boolean;
  failed: boolean;
  onRetry: () => void;
  onConfirm: (locationId: number, meetingDetails: string) => void;
};

export function RequestLocationStep({ items, initialId, initialDetails, loading, failed, onRetry, onConfirm }: LocationStepProps) {
  const [locationId, setLocationId] = useState(initialId);
  const [details, setDetails] = useState(initialDetails);
  const [search, setSearch] = useState('');
  const [error, setError] = useState<string | null>(null);
  const selected = items.find((item) => item.id === locationId);
  const visible = items.filter((item) => searchKey(item.name).includes(searchKey(search.trim())));

  function confirm() {
    const meetingDetails = cleanRequestText(details);
    if (!selected) setError('Chọn một địa điểm hỗ trợ.');
    else if (!meetingDetails || [...meetingDetails].length > 300 || meetingDetails.includes('\0')) {
      setError('Nhập hướng dẫn gặp từ 1 đến 300 ký tự.');
    } else onConfirm(selected.id, meetingDetails);
  }

  return (
    <>
      <Text accessibilityRole="header" style={styles.title}>Bạn cần hỗ trợ ở đâu?</Text>
      <Text style={styles.campus}>Cơ sở Đông Hòa</Text>
      <View style={styles.search}>
        <Image source={require('../../../assets/requester/search.svg')} style={styles.searchIcon} />
        <TextInput accessibilityLabel="Tìm địa điểm" placeholder="Tìm tòa nhà hoặc địa điểm…" placeholderTextColor={authColors.muted}
          value={search} onChangeText={setSearch} style={[styles.inputText, styles.searchInput]} />
      </View>
      {loading ? <ActivityIndicator accessibilityLabel="Đang tải địa điểm" color={authColors.primary} /> : failed ? (
        <>
          <Text accessibilityRole="alert" style={styles.text}>Chưa tải được địa điểm.</Text>
          <PrimaryButton label="Thử lại" onPress={onRetry} dark compact />
        </>
      ) : visible.length === 0 ? <Text style={styles.text}>Không tìm thấy địa điểm phù hợp.</Text> : (
        <View accessibilityRole="radiogroup" style={styles.locations}>
          {visible.map((item) => {
            const checked = locationId === item.id;
            return (
              <Pressable key={item.id} accessibilityRole="radio" accessibilityState={{ checked }}
                onPress={() => { setLocationId(item.id); setError(null); }} style={styles.location}>
                <Image style={styles.searchIcon} source={require('../../../assets/requester/catalogPin.svg')}
                  tintColor={checked ? undefined : '#8C8C99'} />
                <Text style={[styles.inputText, styles.searchInput]}>{item.name}</Text>
                <View style={[styles.radio, checked && styles.checked]} />
              </Pressable>
            );
          })}
        </View>
      )}
      {selected && <Text style={styles.label}>Địa điểm đã chọn · {selected.name}</Text>}
      <RequestField label="Hướng dẫn gặp riêng" value={details} onChangeText={(value) => { setDetails(value); setError(null); }}
        placeholder="Ví dụ: gặp ở sảnh cạnh thang máy" multiline />
      <Text style={styles.text}>Vị trí công khai là khu vực đã chọn. Người được giao hỗ trợ mới có thể xem hướng dẫn gặp trong thời hạn API cho phép.</Text>
      {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
      <PrimaryButton label="Xác nhận vị trí" onPress={confirm} disabled={loading || failed} />
    </>
  );
}

type ReviewProps = {
  body: CreateRequest;
  identity: string;
  locationName: string;
  busy: boolean;
  error: string | null;
  onEdit: () => void;
  onSend: () => void;
};

export function RequestReview({ body, identity, locationName, busy, error, onEdit, onSend }: ReviewProps) {
  const category = categories.find(({ value }) => value === body.category)?.label;
  return (
    <>
      <Text accessibilityRole="header" style={styles.title}>Kiểm tra trước khi gửi</Text>
      <View style={styles.card}>
        <Text style={styles.title}>{body.title}</Text>
        {!!body.description && <Text style={styles.text}>{body.description}</Text>}
        <InfoRow label="Địa điểm" value={`${locationName} · Đông Hòa`} />
        <InfoRow label="Hướng dẫn gặp riêng" value={body.location.meeting_details} />
        <InfoRow label="Loại việc" value={category ?? ''} />
        <InfoRow label="Thời gian dự kiến" value={`${body.estimated_minutes ?? 10} phút`} />
        <InfoRow label="Tên hiển thị" value={identity} />
        <InfoRow label="Hạn nhận sau khi gửi" value="30 phút" />
      </View>
      <View style={[styles.card, styles.points]}>
        <Text style={styles.label}>Điểm thưởng</Text>
        <InfoRow label="Điểm treo cho người giúp" value="10 điểm" />
      </View>
      <View style={styles.card}>
        <View style={styles.checkRow}>
          <View style={styles.checkMark}><Image source={require('../../../assets/communications/check.svg')}
            style={styles.checkIcon} /></View>
          <Text style={styles.text}>Đã chọn địa điểm và nhập hướng dẫn gặp</Text>
        </View>
      </View>
      {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
      <PrimaryButton label="Gửi yêu cầu" onPress={onSend} busy={busy} />
      <Pressable accessibilityRole="button" disabled={busy} onPress={onEdit} style={styles.edit}>
        <Image source={require('../../../assets/requester/back.svg')} style={styles.backIcon} />
        <Text style={styles.label}>Chỉnh sửa</Text>
      </Pressable>
    </>
  );
}

function InfoRow({ label, value }: { label: string; value: string }) {
  return (
    <View style={styles.info}>
      <Text style={styles.text}>{label}</Text>
      <Text style={styles.infoValue}>{value}</Text>
    </View>
  );
}

export function RequestField({ label, multiline, ...props }: TextInputProps & { label: string }) {
  return (
    <View style={styles.field}>
      <Text style={styles.label}>{label}</Text>
      <TextInput {...props} accessibilityLabel={label} multiline={multiline} placeholderTextColor={authColors.muted}
        style={[styles.input, styles.inputText, multiline && styles.multiline]} />
    </View>
  );
}

const styles = StyleSheet.create({
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, lineHeight: 26 },
  text: { color: authColors.muted, flexShrink: 1, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 21 },
  campus: { alignSelf: 'flex-start', backgroundColor: authColors.darkBlue, borderRadius: 12, color: authColors.white, fontFamily: authFonts.bold, fontSize: 14, overflow: 'hidden', paddingHorizontal: 12, paddingVertical: 10 },
  search: { alignItems: 'center', borderColor: authColors.border, borderRadius: 16, borderWidth: 1, flexDirection: 'row', gap: 10, minHeight: 52, paddingHorizontal: 14 },
  searchIcon: { width: 20, height: 20 },
  searchInput: { flex: 1, paddingVertical: 8 },
  locations: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, paddingHorizontal: 14 },
  location: { alignItems: 'center', borderBottomColor: authColors.border, borderBottomWidth: StyleSheet.hairlineWidth, flexDirection: 'row', gap: 10, minHeight: 52 },
  radio: { borderColor: '#BFC3D4', borderRadius: 10, borderWidth: 2, width: 20, height: 20 },
  checked: { borderColor: authColors.primary, borderWidth: 6 },
  card: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, gap: 10, padding: 16 },
  points: { backgroundColor: '#F2F3FA', borderWidth: 0 },
  info: { borderTopColor: authColors.border, borderTopWidth: StyleSheet.hairlineWidth, flexDirection: 'row', gap: 10, justifyContent: 'space-between', paddingTop: 8 },
  infoValue: { color: authColors.darkBlue, flexShrink: 1, fontFamily: authFonts.bold, fontSize: 14, textAlign: 'right' },
  checkRow: { alignItems: 'center', flexDirection: 'row', gap: 8 },
  checkMark: { alignItems: 'center', backgroundColor: '#E3F1E1', borderRadius: 12, height: 24, justifyContent: 'center', width: 24 },
  checkIcon: { width: 14, height: 14 },
  edit: { alignItems: 'center', borderColor: authColors.border, borderRadius: 16, borderWidth: 1, flexDirection: 'row', gap: 8, justifyContent: 'center', minHeight: 48 },
  backIcon: { width: 10.3609, height: 10.35 },
  field: { gap: 6 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
  input: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, minHeight: 48, paddingHorizontal: 14, paddingVertical: 10 },
  inputText: { color: authColors.ink, fontFamily: authFonts.regular, fontSize: 14 },
  multiline: { minHeight: 110, textAlignVertical: 'top' },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
});
