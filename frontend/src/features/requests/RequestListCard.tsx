import { Image } from 'expo-image';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { authColors, authFonts } from '@/ui/authStyles';
import { statusLabels } from './requestProgress';
import type { HelpRequest, RequestHistoryScope } from './requestsApi';

const formatDate = new Intl.DateTimeFormat('vi-VN', { day: '2-digit', month: '2-digit', year: 'numeric' });

export function RequestListCard({ request, scope, onOpen }: { request: HelpRequest; scope: RequestHistoryScope; onOpen: () => void }) {
  const date = new Date(request.created_at);
  const label = scope === 'helped' && request.status === 'in_progress' ? 'Đang giúp' : statusLabels[request.status];
  const participant = scope === 'helped' ? request.requester : request.helper;

  return (
    <Pressable accessibilityRole="button" accessibilityLabel={`${request.title}, ${label}`} onPress={onOpen} style={styles.card}>
      <View style={styles.row}>
        {(request.status === 'open' || request.helper === null) && (
          <Image source={require('../../../assets/requester/requesterCard.svg')} style={styles.requesterIcon} />
        )}
        <Text style={styles.date}>{date.toDateString() === new Date().toDateString() ? 'Hôm nay' : formatDate.format(date)}</Text>
      </View>
      <Text style={styles.cardTitle}>{request.title}</Text>
      <Text style={styles.body}>{request.location.approximate_label}{participant && ` · ${participant.display_name}`}</Text>
      <View style={styles.row}>
        <RequestStatusBadge request={request} label={label} />
        <Text style={styles.link}>Chi tiết →</Text>
      </View>
    </Pressable>
  );
}

export function RequestStatusBadge({ request, label }: { request: HelpRequest; label?: string }) {
  const waiting = request.status === 'open' || request.status === 'awaiting_confirmation';
  return (
    <Text style={[styles.badge, waiting && styles.waiting, request.status === 'completed' && styles.complete]}>
      {label ?? statusLabels[request.status]}
    </Text>
  );
}

const styles = StyleSheet.create({
  row: { alignItems: 'center', flexDirection: 'row', gap: 8, justifyContent: 'space-between' },
  card: { borderColor: '#D7D7DF', borderRadius: 16, borderWidth: 1, gap: 12, paddingHorizontal: 18, paddingVertical: 12 },
  cardTitle: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 16, lineHeight: 23 },
  body: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  date: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 12, marginLeft: 'auto' },
  requesterIcon: { height: 24, width: 24 },
  link: { color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 14 },
  badge: { alignSelf: 'flex-start', backgroundColor: '#1177C1', borderRadius: 24, color: authColors.white, flexShrink: 1, fontFamily: authFonts.bold, fontSize: 13, overflow: 'hidden', paddingHorizontal: 14, paddingVertical: 10 },
  waiting: { backgroundColor: '#FFB818', color: '#332000' },
  complete: { backgroundColor: '#E3F1E1', color: '#205E29' },
});
