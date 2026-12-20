import { Image } from 'expo-image';
import { useEffect, useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestStatusBadge } from './RequestListCard';
import { RequestPersonCard, RequestTimeline } from './RequestProgressCards';
import { remainingMinutes } from './requestProgress';
import type { HelpRequest } from './requestsApi';

const deadlineFormat = new Intl.DateTimeFormat('vi-VN', { dateStyle: 'short', timeStyle: 'short' });

export function WaitingForHelper({ request, live }: { request: HelpRequest; live: boolean }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!live) return;
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 10_000);
    return () => clearInterval(timer);
  }, [live]);
  const remaining = remainingMinutes(request.expires_at, now);

  return (
    <View style={styles.waiting}>
      <View style={styles.ring}>
        <View style={styles.innerRing}>
          <View style={styles.circle}>
            <Image source={require('../../../assets/requester/waitingBell.svg')} style={styles.bell} />
          </View>
        </View>
      </View>
      <View style={styles.center}><RequestStatusBadge request={request} /></View>
      <Text style={styles.waitTitle}>Đang tìm người giúp gần bạn…</Text>
      {request.notified_helper_count !== undefined && (
        <Text style={styles.waitText}>Đã tạo thông báo trong ứng dụng cho {request.notified_helper_count} người giúp gần bạn.</Text>
      )}
      <View style={styles.deadline}>
        <Image source={require('../../../assets/requester/clock.svg')} style={styles.clock} />
        <Text style={styles.waitText}>
          {remaining > 0 ? `Còn khoảng ${remaining} phút · ${deadlineFormat.format(new Date(request.expires_at))}` : 'Đã đến hạn nhận · đang kiểm tra trạng thái'}
        </Text>
      </View>
    </View>
  );
}

type ProgressProps = { request: HelpRequest; canComplete: boolean; busy: boolean; onComplete: () => void; onChat: () => void };

export function RequesterProgress({ request, canComplete, busy, onComplete, onChat }: ProgressProps) {
  const { helper } = request;
  const steps = [
    { label: 'Đã gửi yêu cầu', time: request.created_at },
    { label: helper ? `${helper.display_name} đã nhận giúp` : 'Đã có người nhận giúp', time: request.accepted_at },
    { label: request.helper_done_at ? 'Người giúp đã báo xong' : 'Đang hỗ trợ', time: request.helper_done_at, active: request.status === 'in_progress' },
    { label: request.completed_at ? 'Đã xác nhận hoàn thành' : 'Hoàn thành',
      time: request.completed_at, active: request.status === 'awaiting_confirmation' },
  ];

  return (
    <>
      <RequestTimeline title="Tiến trình yêu cầu" steps={steps} />
      {helper && <RequestPersonCard person={helper} onChat={onChat} />}
      {canComplete && (
        <View style={styles.confirm}>
          <Text style={styles.title}>Bạn đã nhận được hỗ trợ?</Text>
          <Text style={styles.text}>Khi bạn xác nhận, yêu cầu sẽ đóng và {request.reward_points} điểm treo được chuyển cho {helper?.display_name ?? 'người giúp'}.</Text>
          <PrimaryButton label="Xác nhận hoàn thành" onPress={onComplete} disabled={busy} />
        </View>
      )}
    </>
  );
}

const styles = StyleSheet.create({
  waiting: { alignItems: 'center', backgroundColor: '#F2F3FA', borderRadius: 20, gap: 12, padding: 20 },
  center: { alignItems: 'center' },
  ring: { alignItems: 'center', justifyContent: 'center', backgroundColor: '#DBE7F8', borderRadius: 55, width: 110, height: 110 },
  innerRing: { alignItems: 'center', justifyContent: 'center', backgroundColor: '#B5D3F2', borderRadius: 38, width: 74, height: 74 },
  circle: { alignItems: 'center', backgroundColor: authColors.primary, borderRadius: 22, height: 44, justifyContent: 'center', width: 44 },
  bell: { width: 22, height: 22 },
  clock: { width: 16, height: 16 },
  waitTitle: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, textAlign: 'center' },
  waitText: { color: authColors.muted, flexShrink: 1, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20, textAlign: 'center' },
  deadline: { alignItems: 'center', flexDirection: 'row', gap: 6 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 16 },
  text: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  confirm: { backgroundColor: '#E3F1E1', borderRadius: 16, gap: 10, padding: 16 },
});
