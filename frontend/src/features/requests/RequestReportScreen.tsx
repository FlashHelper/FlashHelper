import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, FlatList, KeyboardAvoidingView, Platform, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestField } from './RequestCreationSteps';
import { cleanRequestText, getSubmission } from './requestDraft';
import { requestsApi, type HelpRequest, type ReportReason } from './requestsApi';

const reasons: { code: ReportReason; label: string }[] = [
  { code: 'no_show', label: 'Không đến điểm hẹn' },
  { code: 'harassment', label: 'Quấy rối' },
  { code: 'academic_integrity', label: 'Vi phạm liêm chính học thuật' },
  { code: 'other', label: 'Lý do khác' },
];
const reportStatus = { open: 'Đã tiếp nhận', under_review: 'Đang xem xét', resolved: 'Đã xử lý', dismissed: 'Đã bác bỏ' };
const dateFormat = new Intl.DateTimeFormat('vi-VN', { dateStyle: 'short', timeStyle: 'short' });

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
  const submission = useRef<ReturnType<typeof getSubmission>>(undefined);
  const pending = useRef(false);

  const status = reports.error && 'status' in reports.error ? reports.error.status : undefined;
  const accessChanged = status === 401 || status === 403 || status === 404 || apiErrorCode(reports.error) === 'REQUEST_CHANGED';
  const denied = detail.isError || (reports.isError && (!reports.isFetchNextPageError || accessChanged));
  const items = new Map(reports.currentData?.pages.flatMap(({ items }) => items.map((item) => [item.id, item] as const)));
  const request = preview ? previewRequest : detail.currentData;
  const busy = report.isLoading;
  const canSend = !denied && request?.requester.id === signedInId;

  useEffect(() => {
    if (isUnauthorized(detail.error) || isUnauthorized(reports.error)) onSessionExpired();
  }, [detail.error, reports.error, onSessionExpired]);

  async function submit() {
    if (pending.current || !canSend) return;
    setError(null);
    const value = cleanRequestText(text);
    if (!value || [...value].length > 1000 || value.includes('\0')) {
      setError('Nhập nội dung báo cáo từ 1 đến 1.000 ký tự.');
      return;
    }
    if (preview) {
      setSamples((current) => [...current, value]);
      setText('');
      return;
    }

    const body = { reason_code: reason, reason: value };
    const attempt = getSubmission(JSON.stringify(body), submission.current);
    submission.current = attempt;
    pending.current = true;
    try {
      await reportRequest({ id: requestId, body, key: attempt.key }).unwrap();
      setText('');
      submission.current = undefined;
    } catch (failure) {
      if (isUnauthorized(failure)) onSessionExpired();
      else {
        const code = apiErrorCode(failure);
        if (code === 'REQUEST_CHANGED') {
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
                    {reasons.map(({ code, label }) => (
                      <Pressable key={code} accessibilityRole="radio" accessibilityState={{ checked: code === reason }} disabled={busy}
                        onPress={() => { setReason(code); setError(null); }} style={[styles.card, code === reason && styles.selected]}>
                        <Text style={styles.text}>{label}</Text>
                      </Pressable>
                    ))}
                  </View>
                  <RequestField label="Nội dung báo cáo" value={text} onChangeText={setText} multiline editable={!busy} />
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
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
  text: { color: authColors.ink, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  time: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 12 },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
});
