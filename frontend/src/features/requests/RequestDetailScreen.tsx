import { usePreventRemove } from '@react-navigation/native';
import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { trackEvent } from '@/config/telemetry';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { HelperRequestContent } from './HelperRequestContent';
import { canReportRequest } from './reportModel';
import { categories } from './requestDraft';
import { RequesterProgress, WaitingForHelper } from './RequesterProgress';
import { helperActions, requesterActions, statusLabels } from './requestProgress';
import { requestsApi, type HelpRequest, type HelperAction, type RequesterAction } from './requestsApi';

type Props = {
  requestId: number;
  distance?: number;
  referenceLabel?: string;
  signedInId: number;
  previewItems?: HelpRequest[];
  onPreviewSettle: (id: number, action: RequesterAction) => void;
  onPreviewHelp: (id: number, action: HelperAction) => void;
  onBack: () => void;
  onOpenSupport: (mode: 'chat' | 'report') => void;
  onSessionExpired: () => void;
};

export function RequestDetailScreen({ requestId, distance, referenceLabel, signedInId, previewItems, onPreviewSettle, onPreviewHelp, onBack, onOpenSupport, onSessionExpired }: Props) {
  const { focused, pollingInterval } = useForegroundPolling();
  const query = requestsApi.useGetRequestQuery(requestId, { skip: !!previewItems || !focused, refetchOnMountOrArgChange: true, pollingInterval });
  const [settle, settlement] = requestsApi.useSettleRequestMutation();
  const [actAsHelper, helping] = requestsApi.useActAsHelperMutation();
  const [actionError, setActionError] = useState<string | null>(null);
  const [withdrew, setWithdrew] = useState(false);
  const pending = useRef(false);
  const request = previewItems ? previewItems.find((item) => item.id === requestId) : query.currentData;
  const owner = request?.requester.id === signedInId;
  const actions = owner && request ? requesterActions(request.status) : { cancel: false, complete: false };
  const busy = settlement.isLoading || helping.isLoading || query.isFetching;

  usePreventRemove(helping.isLoading, () => undefined);

  useEffect(() => {
    if (isUnauthorized(query.error)) onSessionExpired();
  }, [onSessionExpired, query.error]);

  useEffect(() => {
    if (withdrew && !helping.isLoading) onBack();
  }, [helping.isLoading, onBack, withdrew]);

  async function runAction(action: RequesterAction) {
    if (pending.current) return;
    setActionError(null);
    if (previewItems) {
      onPreviewSettle(requestId, action);
      return;
    }
    pending.current = true;
    try {
      await settle({ id: requestId, action }).unwrap();
      trackEvent(action === 'complete' ? 'request_completed' : 'request_cancelled', { via: 'detail' });
    } catch (error) {
      if (isUnauthorized(error)) onSessionExpired();
      else if (typeof error === 'object' && error !== null && 'status' in error && error.status === 409) {
        setActionError('Trạng thái yêu cầu đã thay đổi hoặc đang bị giữ. Kiểm tra tiến trình trước khi thử lại.');
      } else setActionError('Chưa xác nhận được kết quả. Hãy kiểm tra trạng thái yêu cầu rồi thử lại.');
    } finally {
      pending.current = false;
    }
  }

  function confirm(action: RequesterAction) {
    const cancel = action === 'cancel';
    const title = cancel ? 'Hủy yêu cầu' : 'Xác nhận hoàn thành';
    Alert.alert(title, cancel ? 'Yêu cầu sẽ đóng và điểm đang treo sẽ được hoàn lại.' : 'Yêu cầu sẽ đóng và điểm đang treo sẽ được chuyển cho người giúp.', [
      { text: 'Quay lại', style: 'cancel' },
      { text: title, style: cancel ? 'destructive' : 'default', onPress: () => void runAction(action) },
    ]);
  }

  async function runHelperAction(action: HelperAction) {
    if (pending.current || !request || !helperActions(request, signedInId)[action]) return;
    setActionError(null);
    pending.current = true;
    try {
      if (previewItems) onPreviewHelp(requestId, action);
      else {
        await actAsHelper({ id: requestId, action }).unwrap();
        if (action === 'accept') trackEvent('request_accepted');
        else if (action === 'mark-done') trackEvent('request_marked_done', { via: 'detail' });
      }
      if (action === 'withdraw') setWithdrew(true);
    } catch (error) {
      const code = apiErrorCode(error);
      if (isUnauthorized(error)) onSessionExpired();
      else if (code === 'PROFILE_INCOMPLETE') setActionError('Bạn cần hoàn tất hồ sơ để nhận giúp.');
      else if (code === 'REQUEST_CHANGED' || code === 'REQUEST_STATE_CONFLICT') {
        setActionError(action === 'accept'
          ? 'Yêu cầu vừa thay đổi và có thể đã có người nhận hoặc đã hết hạn.'
          : 'Trạng thái yêu cầu vừa thay đổi. Hãy kiểm tra tiến trình trước khi thử lại.');
      } else setActionError('Chưa xác nhận được kết quả. Hãy kiểm tra trạng thái yêu cầu rồi thử lại.');
    } finally {
      pending.current = false;
    }
  }

  function confirmHelpAction(action: HelperAction) {
    if (action !== 'withdraw') {
      void runHelperAction(action);
      return;
    }
    Alert.alert('Rút khỏi yêu cầu?', 'Bạn sẽ mất quyền xem hướng dẫn gặp và cuộc trò chuyện của lượt hỗ trợ này.', [
      { text: 'Quay lại', style: 'cancel' },
      { text: 'Rút khỏi yêu cầu', style: 'destructive', onPress: () => void runHelperAction(action) },
    ]);
  }

  return (
    <SafeAreaView edges={['bottom', 'left', 'right']} style={styles.screen}>
      <ScrollView contentContainerStyle={styles.content}>
        {withdrew || (query.isFetching && !request) ? (
          <ActivityIndicator accessibilityLabel="Đang tải chi tiết yêu cầu" color={authColors.primary} />
        ) : query.isError || !request ? (
          <>
            <Text accessibilityRole="alert" style={styles.text}>
              {actionError ?? (apiErrorCode(query.error) === 'REQUEST_CHANGED' ? 'Yêu cầu vừa thay đổi. Hãy tải lại.' : 'Chưa xem được yêu cầu này. Yêu cầu có thể đã hết hạn hoặc không còn được chia sẻ.')}
            </Text>
            {!previewItems && focused && <PrimaryButton label="Thử lại" onPress={() => void query.refetch()} dark compact />}
            <PrimaryButton label="Quay lại danh sách" onPress={onBack} compact />
          </>
        ) : !owner ? (
          <HelperRequestContent request={request} signedInId={signedInId} distance={distance} referenceLabel={referenceLabel}
            busy={busy} action={helping.isLoading ? helping.originalArgs?.action : undefined} error={actionError}
            onAction={confirmHelpAction} onBack={onBack}
            onChat={() => { if (!pending.current) onOpenSupport('chat'); }}
            onReport={() => { if (!pending.current) onOpenSupport('report'); }} />
        ) : (
          <>
            {owner && request.status === 'open' ? <WaitingForHelper request={request} live={pollingInterval > 0} /> : (
              <Text style={styles.status}>{statusLabels[request.status]}</Text>
            )}
            {owner && request.status !== 'open' && (request.accepted_at || request.helper) && (
              <RequesterProgress request={request} canComplete={actions.complete} busy={busy}
                onComplete={() => confirm('complete')} onChat={() => onOpenSupport('chat')} />
            )}
            <Text accessibilityRole="header" style={styles.title}>{request.title}</Text>
            {request.description !== '' && <Text style={styles.text}>{request.description}</Text>}
            <View style={styles.facts}>
              <Text style={styles.label}>Địa điểm</Text>
              <Text style={styles.text}>{request.location.approximate_label} · Đông Hòa{distance !== undefined && ` · Cách khoảng ${Math.round(distance)} m`}</Text>
              {request.location.meeting_details && <Text style={styles.text}>{request.location.meeting_details}</Text>}
              <Text style={styles.label}>Người gửi</Text>
              <Text style={styles.text}>{request.requester.display_name}</Text>
              <Text style={styles.label}>Loại việc và thời gian dự kiến</Text>
              <Text style={styles.text}>{categories.find(({ value }) => value === request.category)?.label} · {request.estimated_minutes} phút</Text>
              <Text style={styles.label}>Điểm thưởng</Text>
              <Text style={styles.text}>{request.reward_points} điểm</Text>
            </View>
            {actionError && <Text accessibilityRole="alert" style={styles.error}>{actionError}</Text>}
            {actions.cancel && (
              <Pressable accessibilityRole="button" disabled={busy} accessibilityState={{ disabled: busy }}
                onPress={() => confirm('cancel')} style={styles.action}>
                <Text style={styles.error}>Hủy yêu cầu</Text>
              </Pressable>
            )}
            {owner && canReportRequest(request, signedInId) && (
              <Pressable accessibilityRole="button" onPress={() => onOpenSupport('report')} style={styles.action}>
                <Text style={styles.label}>Báo cáo yêu cầu này</Text>
              </Pressable>
            )}
          </>
        )}
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1 },
  content: { alignSelf: 'center', gap: 14, maxWidth: 560, padding: 20, width: '100%' },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 28, lineHeight: 36 },
  status: { color: authColors.darkBlue, fontFamily: authFonts.medium, fontSize: 14 },
  facts: { backgroundColor: '#F3F4FB', borderRadius: 16, gap: 6, padding: 16 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14, paddingTop: 8 },
  text: { color: authColors.ink, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 23 },
  action: { alignItems: 'center', borderColor: authColors.border, borderRadius: 14, borderWidth: 1, justifyContent: 'center', minHeight: 44, padding: 10 },
  error: { color: authColors.error, fontFamily: authFonts.bold, fontSize: 14 },
});
