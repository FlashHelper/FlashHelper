import { Image } from 'expo-image';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestStatusBadge } from './RequestListCard';
import { RequestPersonCard, RequestTimeline, requestTime } from './RequestProgressCards';
import { categories } from './requestDraft';
import { helperActions, remainingMinutes } from './requestProgress';
import type { HelpRequest, HelperAction } from './requestsApi';

type Props = {
  request: HelpRequest;
  signedInId: number;
  referenceLabel?: string;
  distance?: number;
  busy: boolean;
  action?: HelperAction;
  error: string | null;
  onAction: (action: HelperAction) => void;
  onBack: () => void;
  onChat: () => void;
  onReport: () => void;
};

export function HelperRequestContent({ request, signedInId, referenceLabel, distance, busy, action, error, onAction, onBack, onChat, onReport }: Props) {
  const assigned = request.helper?.id === signedInId;
  const allowed = helperActions(request, signedInId);
  const remaining = remainingMinutes(request.expires_at, Date.now());
  const category = categories.find(({ value }) => value === request.category)?.label;
  const steps = [
    { label: 'Bạn đã nhận giúp', time: request.accepted_at },
    { label: request.helper_done_at ? 'Đã báo giúp xong' : 'Báo đã giúp xong', time: request.helper_done_at, active: allowed['mark-done'] },
    { label: request.completed_at ? 'Người nhờ đã xác nhận' : 'Người nhờ xác nhận',
      time: request.completed_at, active: request.status === 'awaiting_confirmation' },
  ];

  return (
    <>
      {!assigned && (
        <View style={styles.card}>
          {referenceLabel && (
            <View style={styles.locationRow}>
              <Image source={require('../../../assets/helper/reference.svg')} style={styles.referenceIcon} />
              <Text style={styles.text}>Điểm tham chiếu · {referenceLabel}</Text>
            </View>
          )}
          <View style={styles.locationRow}>
            <Image source={require('../../../assets/helper/destination.svg')} style={styles.destinationIcon} />
            <Text style={styles.text}>Điểm hỗ trợ · {request.location.approximate_label}, Đông Hòa</Text>
          </View>
          {distance !== undefined && <Text style={styles.distance}>Cách điểm tham chiếu khoảng {Math.round(distance)} m</Text>}
        </View>
      )}
      <View style={styles.card}>
        <View style={styles.heading}>
          <Text accessibilityRole="header" style={styles.title}>{request.title}</Text>
          <RequestStatusBadge request={request} label={assigned && request.status === 'in_progress' ? 'Đang giúp' : undefined} />
        </View>
        {!!request.description && <Text style={styles.text}>{request.description}</Text>}
        {assigned ? (
          <>
            <InfoRow label="Điểm hỗ trợ" value={request.location.approximate_label} />
            {request.location.meeting_details && <InfoRow label="Hướng dẫn gặp riêng" value={request.location.meeting_details} />}
            {request.accepted_at && <InfoRow label="Nhận lúc" value={requestTime.format(new Date(request.accepted_at))} />}
          </>
        ) : (
          <>
            <InfoRow label="Thời gian dự kiến" value={`~${request.estimated_minutes} phút`} />
            {category && <InfoRow label="Loại việc" value={category} />}
            <InfoRow label="Người nhờ" value={`${request.requester.display_name}${request.requester.is_verified ? ' · HCMUT ✓' : ''}`} />
            {request.status === 'open' && <InfoRow label="Hạn nhận" value={remaining > 0 ? `Còn khoảng ${remaining} phút` : 'Đang kiểm tra hạn nhận'} />}
          </>
        )}
        <InfoRow label="Điểm thưởng" value={`+${request.reward_points} điểm`} reward />
      </View>
      {assigned && (
        <>
          <RequestPersonCard person={request.requester} role="người nhờ" onChat={onChat} chatDisabled={action !== undefined} />
          <RequestTimeline title="Tiến trình" steps={steps} checkIcon={require('../../../assets/helper/done.svg')} />
        </>
      )}
      {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
      {allowed.accept && (
        <>
          <Text style={styles.text}>Hướng dẫn gặp riêng và trò chuyện sẽ mở sau khi bạn nhận giúp.</Text>
          <PrimaryButton label="Nhận giúp" onPress={() => onAction('accept')} disabled={busy} busy={action === 'accept'} />
        </>
      )}
      {allowed['mark-done'] && (
        <View style={styles.confirm}>
          <Text style={styles.label}>Đã giúp xong?</Text>
          <Text style={styles.text}>Điểm thưởng được cộng khi người nhờ xác nhận hoàn thành.</Text>
          <PrimaryButton label="Tôi đã giúp xong" onPress={() => onAction('mark-done')} disabled={busy} busy={action === 'mark-done'} />
        </View>
      )}
      {assigned && request.status === 'awaiting_confirmation' && (
        <Text accessibilityLiveRegion="polite" style={[styles.card, styles.text]}>Bạn đã báo giúp xong. Đang chờ người nhờ xác nhận hoàn thành.</Text>
      )}
      {allowed.withdraw ? (
        <Pressable accessibilityRole="button" accessibilityState={{ disabled: busy, busy: action === 'withdraw' }} disabled={busy}
          onPress={() => onAction('withdraw')} style={styles.secondary}>
          <Text style={styles.error}>{action === 'withdraw' ? 'Đang rút khỏi yêu cầu…' : 'Rút khỏi yêu cầu'}</Text>
        </Pressable>
      ) : !assigned && (
        <Pressable accessibilityRole="button" accessibilityState={{ disabled: busy }} disabled={busy}
          onPress={onBack} style={styles.secondary}>
          <Image source={require('../../../assets/requester/back.svg')} style={styles.backIcon} />
          <Text style={styles.label}>Quay lại danh sách</Text>
        </Pressable>
      )}
      {assigned && (
        <Pressable accessibilityRole="button" disabled={action !== undefined} accessibilityState={{ disabled: action !== undefined }}
          onPress={onReport} style={styles.secondary}>
          <Text style={styles.label}>Báo cáo yêu cầu này</Text>
        </Pressable>
      )}
    </>
  );
}

function InfoRow({ label, value, reward }: { label: string; value: string; reward?: boolean }) {
  return (
    <View style={styles.info}>
      <Text style={styles.text}>{label}</Text>
      <Text style={[styles.infoValue, reward && styles.reward]}>{value}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, gap: 12, padding: 16 },
  heading: { alignItems: 'flex-start', flexDirection: 'row', gap: 10 },
  title: { color: authColors.darkBlue, flex: 1, fontFamily: authFonts.bold, fontSize: 17, lineHeight: 24 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
  text: { color: authColors.muted, flexShrink: 1, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 21 },
  locationRow: { alignItems: 'center', flexDirection: 'row', gap: 8 },
  referenceIcon: { height: 20, width: 20, marginHorizontal: 2 },
  destinationIcon: { height: 24, width: 24 },
  distance: { alignSelf: 'flex-start', backgroundColor: '#F2F3FA', borderRadius: 12, color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 14, overflow: 'hidden', padding: 8 },
  info: { borderTopColor: authColors.border, borderTopWidth: StyleSheet.hairlineWidth, flexDirection: 'row', gap: 10, justifyContent: 'space-between', paddingTop: 8 },
  infoValue: { color: authColors.darkBlue, flexShrink: 1, fontFamily: authFonts.bold, fontSize: 14, lineHeight: 21, textAlign: 'right' },
  reward: { color: '#207325' },
  confirm: { backgroundColor: '#E3F1E1', borderRadius: 16, gap: 10, padding: 16 },
  backIcon: { width: 10.3609, height: 10.35 },
  secondary: { alignItems: 'center', borderColor: authColors.border, borderRadius: 14, borderWidth: 1, flexDirection: 'row', gap: 8, justifyContent: 'center', minHeight: 44, padding: 10 },
  error: { color: authColors.error, fontFamily: authFonts.bold, fontSize: 14 },
});
