import { Image } from 'expo-image';
import { StyleSheet, Text, View } from 'react-native';

import type { HelpRequest } from '@/features/requests/requestsApi';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';

const dateFormat = new Intl.DateTimeFormat('vi-VN', { day: '2-digit', month: '2-digit' });

export function RequestCard({ request, onOpen }: { request: HelpRequest; onOpen: () => void }) {
  return (
    <View style={styles.card}>
      <View style={styles.row}>
        <View style={styles.flex}>
          <Text style={styles.title}>{request.title}</Text>
          <Text style={styles.meta}>{dateFormat.format(new Date(request.created_at))} · ~{request.estimated_minutes} phút</Text>
        </View>
        <View style={styles.place}>
          <Image source={require('../../../assets/home/location.svg')} style={styles.pin} />
          <Text style={styles.placeLabel}>{request.location.approximate_label}</Text>
        </View>
      </View>
      <View style={styles.divider}>
        <Image source={require('../../../assets/home/divider.svg')} style={styles.dividerImage} />
      </View>
      <View style={styles.row}>
        <View style={styles.flex}>
          <Text style={styles.requesterLabel}>Người nhờ</Text>
          <Text style={styles.requester}>{request.requester.display_name}{request.requester.is_verified && ' · HCMUT ✓'}</Text>
        </View>
        {request.distance_m !== undefined && (
          <Text accessibilityLabel={`Cách khoảng ${Math.round(request.distance_m)} mét`} style={styles.distance}>
            Cách ~{Math.round(request.distance_m)} m
          </Text>
        )}
      </View>
      <PrimaryButton label="Xem chi tiết" onPress={onOpen} dark compact />
    </View>
  );
}

const styles = StyleSheet.create({
  card: { backgroundColor: authColors.white, borderColor: '#0000001F', borderRadius: 28, borderWidth: 1, gap: 8, paddingHorizontal: 17, paddingVertical: 10 },
  row: { alignItems: 'center', flexDirection: 'row', gap: 8 },
  flex: { flex: 1 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, letterSpacing: -0.4, lineHeight: 28 },
  meta: { color: '#646464', fontFamily: authFonts.regular, fontSize: 14, letterSpacing: -0.3, lineHeight: 24 },
  place: { alignItems: 'center', maxWidth: '30%', minWidth: 56 },
  pin: { height: 23.9108, width: 27.936 },
  placeLabel: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 12, lineHeight: 17, textAlign: 'center' },
  divider: { height: 1, overflow: 'hidden' },
  dividerImage: { height: 1, width: 291 },
  requesterLabel: { color: '#4646A6', fontFamily: authFonts.medium, fontSize: 12, lineHeight: 24 },
  requester: { color: authColors.darkBlue, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 24 },
  distance: { backgroundColor: '#1177C1', borderRadius: 24, color: authColors.white, fontFamily: authFonts.bold, fontSize: 13, lineHeight: 24, overflow: 'hidden', paddingHorizontal: 12, paddingVertical: 10 },
});
