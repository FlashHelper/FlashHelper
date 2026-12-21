import { useEffect, useMemo, useRef, useState } from 'react';
import { ActivityIndicator, FlatList, KeyboardAvoidingView, Platform, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { trackEvent } from '@/config/telemetry';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestField } from './RequestCreationSteps';
import {
  availableReportReasons,
  buildReportPayload,
  canReportRequest,
  maxEvidenceMessages,
  reportBlocksSettlement,
  toggleEvidenceMessageId,
} from './reportModel';
import { getSubmission } from './requestDraft';
import { chatPeer } from './requestProgress';
import { requestsApi, type HelpRequest, type ReportReason, type RequestMessage } from './requestsApi';

const reportStatus = { open: 'Đã tiếp nhận', under_review: 'Đang xem xét', resolved: 'Đã xử lý', dismissed: 'Đã bác bỏ' };
const dateFormat = new Intl.DateTimeFormat('vi-VN', { dateStyle: 'short', timeStyle: 'short' });

function sampleEvidenceMessages(request: HelpRequest | undefined, signedInId: number): RequestMessage[] {
  const peer = request && chatPeer(request, signedInId);
  const actor = request && (request.requester.id === signedInId ? request.requester : request.helper);
  if (!request || !peer || !actor) return [];
  const now = Date.now();
  return [
    { id: 2, request_id: request.id, sender: actor, text: 'Được, mình đang ở sảnh.', created_at: new Date(now - 60_000).toISOString() },
    { id: 1, request_id: request.id, sender: peer, text: 'Mình sẽ tới điểm hỗ trợ nhé.', created_at: new Date(now - 120_000).toISOString() },
  ];
}

function evidenceLoadErrorMessage(error: unknown) {
  const code = apiErrorCode(error);
  const status = typeof error === 'object' && error !== null && 'status' in error ? error.status : undefined;
  if (code === 'CHAT_EXPIRED') {
    return 'Tin nhắn của lượt hỗ trợ này đã quá hạn 24 giờ. Bạn vẫn có thể gửi báo cáo bằng văn bản.';
  }
  if (status === 403 || status === 404 || code === 'PARTICIPANT_FORBIDDEN' || code === 'NOT_FOUND') {
    return 'Không có tin nhắn khả dụng để đính kèm cho lượt hỗ trợ này. Bạn vẫn có thể gửi báo cáo bằng văn bản.';
  }
  return 'Chưa tải được tin nhắn để đính kèm. Bạn vẫn có thể gửi báo cáo bằng văn bản hoặc thử lại.';
}

type Props = {
  requestId: number;
  signedInId: number;
  previewRequest?: HelpRequest;
  preview: boolean;
  onSessionExpired: () => void;
};

export function RequestReportScreen({ requestId, signedInId, previewRequest, preview, onSessionExpired }: Props) {
  const { focused, pollingInterval } = useForegroundPolling();
  const skip = preview || !focused;
  const detail = requestsApi.useGetRequestQuery(requestId, { skip, refetchOnMountOrArgChange: true, pollingInterval });
  const reports = requestsApi.useGetReportsInfiniteQuery(requestId, { skip, refetchOnMountOrArgChange: true });
  const [reportRequest, report] = requestsApi.useReportRequestMutation();
  const [text, setText] = useState('');
  const [reason, setReason] = useState<ReportReason>('other');
  const [error, setError] = useState<string | null>(null);
  const [samples, setSamples] = useState<string[]>([]);
  const [evidenceOpen, setEvidenceOpen] = useState(false);
  const [selectedMessageIds, setSelectedMessageIds] = useState<number[]>([]);
  const submission = useRef<ReturnType<typeof getSubmission>>(undefined);
  const lastAssignment = useRef<string>(undefined);
  const pending = useRef(false);

  const status = reports.error && 'status' in reports.error ? reports.error.status : undefined;
  const accessChanged = status === 401 || status === 403 || status === 404 || apiErrorCode(reports.error) === 'REQUEST_CHANGED';
  const denied = detail.isError || (reports.isError && (!reports.isFetchNextPageError || accessChanged));
  const items = new Map(reports.currentData?.pages.flatMap(({ items }) => items.map((item) => [item.id, item] as const)));
  const request = preview ? previewRequest : detail.currentData;
  const busy = report.isLoading;
  const canSend = !denied && canReportRequest(request, signedInId);
  const reasons = useMemo(() => availableReportReasons(request, signedInId), [request, signedInId]);
  const blocksSettlement = canSend && reportBlocksSettlement(request, signedInId, reason);
  const peer = request ? chatPeer(request, signedInId) : null;
  const canAttachEvidence = canSend && peer !== null;
  const assignment = peer && request ? `${request.helper?.id}:${request.accepted_at}` : undefined;

  const skipMessages = preview || !focused || !evidenceOpen || !canAttachEvidence;
  const messages = requestsApi.useGetMessagesInfiniteQuery(requestId, { skip: skipMessages, refetchOnMountOrArgChange: true });
  const previewMessages = useMemo(
    () => (preview ? sampleEvidenceMessages(request, signedInId) : []),
    [preview, request, signedInId],
  );
  const liveMessages = new Map(messages.currentData?.pages.flatMap(({ items }) => items.map((item) => [item.id, item] as const)));
  const messageEntries = preview ? previewMessages : [...liveMessages.values()];
  const selectedSet = new Set(selectedMessageIds);
  const atLimit = selectedMessageIds.length >= maxEvidenceMessages;

  useEffect(() => {
    if (isUnauthorized(detail.error) || isUnauthorized(reports.error) || isUnauthorized(messages.error)) onSessionExpired();
  }, [detail.error, reports.error, messages.error, onSessionExpired]);

  useEffect(() => {
    if (!reasons.some(({ code }) => code === reason)) setReason('other');
  }, [reason, reasons]);

  useEffect(() => {
    if (!canAttachEvidence) {
      setSelectedMessageIds((current) => (current.length > 0 ? [] : current));
      lastAssignment.current = undefined;
      return;
    }
    if (lastAssignment.current && lastAssignment.current !== assignment) {
      setSelectedMessageIds([]);
    }
    lastAssignment.current = assignment;
  }, [assignment, canAttachEvidence]);

  function toggleMessage(id: number) {
    if (busy) return;
    setError(null);
    setSelectedMessageIds((current) => toggleEvidenceMessageId(current, id, maxEvidenceMessages));
  }

  async function submit() {
    if (pending.current || !canSend) return;
    setError(null);
    const prepared = buildReportPayload(reason, text, canAttachEvidence ? selectedMessageIds : []);
    if ('error' in prepared) {
      setError(prepared.error);
      return;
    }

    const { body } = prepared;
    if (preview) {
      const evidenceNote = body.message_ids ? ` (đính kèm ${body.message_ids.length} tin nhắn)` : '';
      setSamples((current) => [...current, `${body.reason}${evidenceNote}`]);
      setText('');
      setSelectedMessageIds([]);
      return;
    }

    const hasEvidence = (body.message_ids?.length ?? 0) > 0;
    const attempt = getSubmission(JSON.stringify(body), submission.current);
    submission.current = attempt;
    pending.current = true;
    try {
      await reportRequest({ id: requestId, body, key: attempt.key }).unwrap();
      trackEvent('report_submitted', {
        reason_code: body.reason_code,
        has_evidence: hasEvidence,
        evidence_count: body.message_ids?.length ?? 0,
      });
      setText('');
      setSelectedMessageIds([]);
      submission.current = undefined;
    } catch (failure) {
      if (isUnauthorized(failure)) onSessionExpired();
      else {
        const code = apiErrorCode(failure);
        const failureStatus = typeof failure === 'object' && failure !== null && 'status' in failure ? failure.status : undefined;
        if (code === 'CHAT_EXPIRED') {
          setError('Tin nhắn đã chọn đã quá hạn 24 giờ. Hãy bỏ chọn tin nhắn để gửi lại báo cáo.');
          if (!skipMessages) void messages.refetch();
        } else if (
          hasEvidence &&
          (code === 'NOT_FOUND' || code === 'PARTICIPANT_FORBIDDEN' || failureStatus === 403 || failureStatus === 404)
        ) {
          setError('Tin nhắn đính kèm không hợp lệ hoặc không thuộc cùng một lượt hỗ trợ. Hãy kiểm tra lại danh sách tin nhắn.');
          if (!skipMessages) void messages.refetch();
        } else if (code === 'REQUEST_CHANGED') {
          setError('Quyền truy cập hoặc trạng thái yêu cầu vừa thay đổi. Hãy kiểm tra trước khi gửi lại.');
        } else if (code === 'IDEMPOTENCY_CONFLICT') {
          setError('Lần gửi này xung đột với một lần gửi trước. Kiểm tra nội dung đã xuất hiện trước khi gửi mới.');
          submission.current = undefined;
        } else setError('Chưa xác nhận được kết quả gửi. Bạn có thể thử lại với cùng nội dung.');
      }
    } finally {
      pending.current = false;
    }
  }

  function refresh() {
    void detail.refetch();
    void reports.refetch();
    if (!skipMessages) void messages.refetch();
  }

  return (
    <SafeAreaView style={styles.screen} edges={['bottom', 'left', 'right']}>
      <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <FlatList
          data={denied ? [] : [...items.values()]}
          contentContainerStyle={styles.content}
          keyboardShouldPersistTaps="handled"
          keyExtractor={(item) => String(item.id)}
          onRefresh={preview ? undefined : refresh}
          refreshing={!preview && reports.isFetching && !reports.isFetchingNextPage && !!reports.currentData}
          ListEmptyComponent={reports.isLoading || detail.isLoading ? <ActivityIndicator color={authColors.primary} /> : denied ? (
            <View style={styles.gap}>
              <Text accessibilityRole="alert" style={styles.text}>Chưa tải được báo cáo của yêu cầu.</Text>
              <PrimaryButton label="Thử lại" onPress={refresh} dark compact />
            </View>
          ) : samples.length === 0 ? <Text style={styles.text}>Bạn chưa gửi báo cáo nào.</Text> : undefined}
          renderItem={({ item }) => (
            <View style={styles.card}>
              <Text style={styles.label}>{reportStatus[item.status]}</Text>
              <Text style={styles.text}>{item.reason}</Text>
              {item.resolution && <Text style={styles.text}>{item.resolution}</Text>}
              <Text style={styles.time}>{dateFormat.format(new Date(item.created_at))}</Text>
            </View>
          )}
          ListFooterComponent={(
            <View style={styles.gap}>
              {reports.hasNextPage && !denied && (
                <PrimaryButton label="Tải thêm báo cáo" onPress={() => void reports.fetchNextPage()}
                  disabled={reports.isFetching && !reports.isFetchingNextPage} busy={reports.isFetchingNextPage} compact />
              )}
              {preview && samples.map((sample, index) => <Text key={index} style={[styles.card, styles.text]}>{sample}</Text>)}
              {canSend && (
                <>
                  <Text style={styles.label}>Lý do báo cáo</Text>
                  <View accessibilityRole="radiogroup" style={styles.gap}>
                    {reasons.map(({ code, label, recommended }) => (
                      <Pressable key={code} accessibilityRole="radio" accessibilityState={{ checked: code === reason, disabled: busy }}
                        disabled={busy} onPress={() => { setReason(code); setError(null); }}
                        style={[styles.card, code === reason && styles.selected]}>
                        <Text style={styles.text}>{label}</Text>
                        {recommended && <Text style={styles.hint}>Phù hợp khi đang chờ người nhờ xác nhận</Text>}
                      </Pressable>
                    ))}
                  </View>
                  {blocksSettlement && (
                    <View accessibilityLiveRegion="polite" style={styles.notice}>
                      <Text style={styles.noticeText}>
                        Điểm thưởng của yêu cầu sẽ được tạm giữ để kiểm duyệt cho đến khi báo cáo này được xử lý.
                      </Text>
                    </View>
                  )}
                  <RequestField label="Nội dung báo cáo" value={text} onChangeText={setText} multiline editable={!busy} />
                  {canAttachEvidence && (
                    <View style={styles.evidenceBox}>
                      <Pressable accessibilityRole="button" accessibilityState={{ expanded: evidenceOpen, disabled: busy }}
                        disabled={busy} onPress={() => setEvidenceOpen((open) => !open)} style={styles.evidenceHeader}>
                        <View style={styles.evidenceTitleWrap}>
                          <Text style={styles.label}>Đính kèm tin nhắn làm bằng chứng (tối đa {maxEvidenceMessages})</Text>
                          <Text style={styles.time}>
                            Đã chọn {selectedMessageIds.length}/{maxEvidenceMessages}
                            {atLimit ? ' · Đã đạt giới hạn' : ''}
                          </Text>
                        </View>
                        <Text style={styles.toggleLabel}>{evidenceOpen ? 'Ẩn' : 'Mở'}</Text>
                      </Pressable>
                      {selectedMessageIds.length > 0 && (
                        <Pressable accessibilityRole="button" disabled={busy}
                          onPress={() => { setSelectedMessageIds([]); setError(null); }} style={styles.clearLink}>
                          <Text style={styles.toggleLabel}>Bỏ chọn tất cả</Text>
                        </Pressable>
                      )}
                      {evidenceOpen && (
                        <View style={styles.gap}>
                          {!preview && messages.isLoading && !messages.currentData ? (
                            <ActivityIndicator accessibilityLabel="Đang tải tin nhắn" color={authColors.primary} />
                          ) : !preview && messages.isError && !messages.currentData ? (
                            <View style={styles.gap}>
                              <Text accessibilityRole="alert" style={styles.text}>{evidenceLoadErrorMessage(messages.error)}</Text>
                              <PrimaryButton label="Tải lại tin nhắn" onPress={() => void messages.refetch()} compact />
                            </View>
                          ) : messageEntries.length === 0 ? (
                            <Text style={styles.text}>
                              Chưa có tin nhắn khả dụng để đính kèm (hoặc tin nhắn đã quá hạn 24 giờ). Bạn vẫn có thể gửi báo cáo bình thường.
                            </Text>
                          ) : (
                            <>
                              {messageEntries.map((item) => {
                                const checked = selectedSet.has(item.id);
                                const itemDisabled = busy || (!checked && atLimit);
                                return (
                                  <Pressable key={item.id} accessibilityRole="checkbox"
                                    accessibilityState={{ checked, disabled: itemDisabled }}
                                    disabled={itemDisabled} onPress={() => toggleMessage(item.id)}
                                    style={[styles.messageItem, checked && styles.selected, itemDisabled && !checked && styles.disabledItem]}>
                                    <View style={styles.messageRow}>
                                      <View style={[styles.checkbox, checked && styles.checkboxChecked]}>
                                        {checked && <Text style={styles.checkmark}>✓</Text>}
                                      </View>
                                      <View style={styles.messageBody}>
                                        <View style={styles.messageMeta}>
                                          <Text style={styles.messageSender} numberOfLines={1}>{item.sender.display_name}</Text>
                                          <Text style={styles.time}>{dateFormat.format(new Date(item.created_at))}</Text>
                                        </View>
                                        <Text style={styles.text} numberOfLines={2}>{item.text}</Text>
                                      </View>
                                    </View>
                                  </Pressable>
                                );
                              })}
                              {!preview && messages.hasNextPage && (
                                <PrimaryButton label={messages.isFetchNextPageError ? 'Thử tải lại tin nhắn cũ' : 'Tải tin nhắn cũ hơn'}
                                  onPress={() => void messages.fetchNextPage()}
                                  disabled={messages.isFetching && !messages.isFetchingNextPage}
                                  busy={messages.isFetchingNextPage} compact />
                              )}
                            </>
                          )}
                        </View>
                      )}
                    </View>
                  )}
                  {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
                  <PrimaryButton label="Gửi báo cáo" onPress={() => void submit()} busy={busy} dark />
                </>
              )}
            </View>
          )}
        />
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1 },
  content: { alignSelf: 'center', gap: 12, maxWidth: 560, padding: 20, width: '100%' },
  gap: { gap: 10 },
  card: { borderColor: authColors.border, borderRadius: 14, borderWidth: 1, gap: 6, padding: 12 },
  selected: { backgroundColor: '#E3EFFC', borderColor: authColors.primary },
  notice: { backgroundColor: '#FFF6E5', borderColor: '#E8C480', borderRadius: 14, borderWidth: 1, padding: 12 },
  noticeText: { color: authColors.ink, fontFamily: authFonts.medium, fontSize: 13, lineHeight: 19 },
  evidenceBox: { borderColor: authColors.border, borderRadius: 14, borderWidth: 1, gap: 10, padding: 12 },
  evidenceHeader: { alignItems: 'center', flexDirection: 'row', gap: 10, justifyContent: 'space-between', minHeight: 44 },
  evidenceTitleWrap: { flex: 1, gap: 2 },
  toggleLabel: { color: authColors.primary, fontFamily: authFonts.bold, fontSize: 13 },
  clearLink: { alignSelf: 'flex-start', paddingVertical: 2 },
  messageItem: { borderColor: authColors.border, borderRadius: 12, borderWidth: 1, padding: 10 },
  disabledItem: { opacity: 0.55 },
  messageRow: { alignItems: 'flex-start', flexDirection: 'row', gap: 10 },
  checkbox: { alignItems: 'center', borderColor: authColors.border, borderRadius: 6, borderWidth: 1.5, height: 22, justifyContent: 'center', marginTop: 2, width: 22 },
  checkboxChecked: { backgroundColor: authColors.primary, borderColor: authColors.primary },
  checkmark: { color: authColors.white, fontFamily: authFonts.bold, fontSize: 13, lineHeight: 16 },
  messageBody: { flex: 1, gap: 4 },
  messageMeta: { alignItems: 'center', flexDirection: 'row', gap: 8, justifyContent: 'space-between' },
  messageSender: { color: authColors.darkBlue, flexShrink: 1, fontFamily: authFonts.bold, fontSize: 13 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
  hint: { color: authColors.primary, fontFamily: authFonts.medium, fontSize: 12 },
  text: { color: authColors.ink, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  time: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 12 },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
});
