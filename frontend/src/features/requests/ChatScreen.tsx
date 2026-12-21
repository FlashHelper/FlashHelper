import { Image } from 'expo-image';
import { useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Alert, FlatList, KeyboardAvoidingView, Platform, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { trackEvent } from '@/config/telemetry';
import { useForegroundPolling } from '@/navigation/useForegroundPolling';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { RequestStatusBadge } from './RequestListCard';
import { requestTime } from './RequestProgressCards';
import { getSubmission, validChatText } from './requestDraft';
import { canSendChat, chatCompletionAction, chatPeer } from './requestProgress';
import { requestsApi, type HelpRequest, type RequestMessage, type PublicUser } from './requestsApi';

type Props = {
  requestId: number;
  distance?: number;
  actor: PublicUser;
  preview: boolean;
  previewRequest?: HelpRequest;
  onPreviewComplete: (action: 'complete' | 'mark-done') => void;
  onSessionExpired: () => void;
};

const accessCodes = new Set(['REQUEST_CHANGED', 'CHAT_READ_ONLY', 'CHAT_EXPIRED']);

function sampleMessages(request: HelpRequest | undefined, actor: PublicUser): RequestMessage[] {
  const peer = request && chatPeer(request, actor.id);
  if (!request || !peer) return [];
  const now = Date.now();
  return [
    { id: 2, request_id: request.id, sender: { id: actor.id, display_name: actor.display_name, is_verified: actor.is_verified },
      text: 'Được, mình đang ở sảnh.', created_at: new Date(now - 60_000).toISOString() },
    { id: 1, request_id: request.id, sender: peer, text: 'Mình sẽ tới điểm hỗ trợ nhé.', created_at: new Date(now - 120_000).toISOString() },
  ];
}

export function ChatScreen({ requestId, distance, actor, preview, previewRequest, onPreviewComplete, onSessionExpired }: Props) {
  const { focused, foreground, pollingInterval } = useForegroundPolling();
  const skip = preview || !focused || !foreground;
  const detail = requestsApi.useGetRequestQuery(requestId, { skip, refetchOnMountOrArgChange: true, pollingInterval });
  const messages = requestsApi.useGetMessagesInfiniteQuery(requestId, { skip, refetchOnMountOrArgChange: true, pollingInterval });
  const [send, sending] = requestsApi.useSendMessageMutation();
  const [settle, settling] = requestsApi.useSettleRequestMutation();
  const [help, helping] = requestsApi.useActAsHelperMutation();
  const [draft, setDraft] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [previewMessages, setPreviewMessages] = useState(() => preview ? sampleMessages(previewRequest, actor) : []);
  const [freshAfter, setFreshAfter] = useState<number | null>(null);
  const lastSubmission = useRef<ReturnType<typeof getSubmission>>(undefined);
  const lastAssignment = useRef<string>(undefined);
  const pending = useRef(false);

  const request = preview ? previewRequest : detail.currentData;
  const peer = request && chatPeer(request, actor.id);
  const assignment = peer && request ? `${request.helper?.id}:${request.accepted_at}` : undefined;
  const permissionStatus = messages.error && 'status' in messages.error ? messages.error.status : undefined;
  const changed = permissionStatus === 401 || permissionStatus === 403 || permissionStatus === 404 || apiErrorCode(messages.error) === 'REQUEST_CHANGED';
  const reload = messages.isError && (!messages.isFetchNextPageError || changed);
  const checkingAccess = freshAfter !== null && ((messages.fulfilledTimeStamp ?? 0) < freshAfter || messages.isFetching);
  const denied = detail.isError || reload || (!!request && !peer);
  const visible = (preview || !skip) && !!peer && !denied && !checkingAccess;
  const canSend = visible && !!request && canSendChat(request, actor.id);
  const completion = visible && request ? chatCompletionAction(request, actor.id) : undefined;
  const busy = sending.isLoading || settling.isLoading || helping.isLoading;
  const waiting = (!request && detail.isFetching) || (!messages.currentData && messages.isFetching) || checkingAccess;
  const rows = new Map(messages.currentData?.pages.flatMap(({ items }) => items.map((item) => [item.id, item] as const)));

  useEffect(() => {
    if (isUnauthorized(detail.error) || isUnauthorized(messages.error)) onSessionExpired();
  }, [detail.error, messages.error, onSessionExpired]);

  useEffect(() => {
    if (freshAfter !== null && !checkingAccess) setFreshAfter(null);
  }, [checkingAccess, freshAfter]);

  useEffect(() => {
    if (!assignment) return;
    if (lastAssignment.current && lastAssignment.current !== assignment) {
      setDraft('');
      lastSubmission.current = undefined;
      setError('Lượt hỗ trợ vừa thay đổi. Hãy kiểm tra người đang trò chuyện trước khi gửi.');
    }
    lastAssignment.current = assignment;
  }, [assignment]);

  async function submit() {
    if (pending.current || !canSend || assignment !== lastAssignment.current) return;
    setError(null);
    if (!validChatText(draft)) {
      setError('Nhập tin nhắn từ 1 đến 2.000 ký tự.');
      return;
    }
    if (preview) {
      const now = Date.now();
      const sender = { id: actor.id, display_name: actor.display_name, is_verified: actor.is_verified };
      setPreviewMessages((items) => [{ id: now, request_id: requestId, sender, text: draft, created_at: new Date(now).toISOString() }, ...items]);
      setDraft('');
      return;
    }

    const attempt = getSubmission(JSON.stringify([requestId, assignment, draft]), lastSubmission.current);
    lastSubmission.current = attempt;
    pending.current = true;
    try {
      await send({ id: requestId, text: draft, key: attempt.key }).unwrap();
      trackEvent('chat_message_sent');
      setDraft('');
      lastSubmission.current = undefined;
    } catch (failure) {
      const code = apiErrorCode(failure);
      const status = typeof failure === 'object' && failure !== null && 'status' in failure ? failure.status : undefined;
      if (isUnauthorized(failure)) onSessionExpired();
      else if (status === 403 || status === 404 || (typeof code === 'string' && accessCodes.has(code))) {
        setFreshAfter(Math.max(Date.now(), (messages.fulfilledTimeStamp ?? 0) + 1));
        setError('Quyền gửi hoặc trạng thái yêu cầu vừa thay đổi. Kiểm tra cuộc trò chuyện trước khi gửi lại.');
      } else if (code === 'IDEMPOTENCY_CONFLICT') {
        lastSubmission.current = undefined;
        setError('Lần gửi xung đột với một lần gửi trước. Kiểm tra lịch sử trò chuyện trước khi gửi mới.');
      } else setError('Chưa xác nhận được kết quả gửi. Có thể thử lại với cùng nội dung.');
    } finally {
      pending.current = false;
    }
  }

  async function complete(action: 'complete' | 'mark-done') {
    if (pending.current || action !== completion || assignment !== lastAssignment.current) return;
    setError(null);
    if (preview) {
      onPreviewComplete(action);
      return;
    }
    pending.current = true;
    try {
      if (action === 'complete') {
        await settle({ id: requestId, action }).unwrap();
        trackEvent('request_completed', { via: 'chat' });
      } else {
        await help({ id: requestId, action }).unwrap();
        trackEvent('request_marked_done', { via: 'chat' });
      }
    } catch (failure) {
      if (isUnauthorized(failure)) onSessionExpired();
      else setError('Chưa xác nhận được kết quả. Hãy kiểm tra trạng thái yêu cầu rồi thử lại.');
    } finally {
      pending.current = false;
    }
  }

  function pressCompletion() {
    if (completion === 'mark-done') void complete(completion);
    if (completion === 'complete') {
      Alert.alert('Xác nhận hoàn thành?', 'Yêu cầu sẽ đóng và điểm đang treo sẽ được chuyển cho người giúp.', [
        { text: 'Quay lại', style: 'cancel' },
        { text: 'Xác nhận', onPress: () => void complete('complete') },
      ]);
    }
  }

  function refresh() {
    if (skip) return;
    void detail.refetch();
    void messages.refetch();
  }

  const entries = visible ? (preview ? previewMessages : [...rows.values()]) : [];

  return (
    <SafeAreaView style={styles.safe} edges={['bottom', 'left', 'right']}>
      <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        {request && peer && !detail.isError && (preview || !skip) && (
          <View style={styles.summary}>
            <View style={styles.summaryRow}>
              <View style={styles.summaryText}>
                <Text accessibilityRole="header" style={styles.title}>{request.title}</Text>
                <Text style={styles.caption}>
                  {request.requester.id === actor.id ? 'Người giúp' : 'Người nhờ'} · {peer.display_name}
                  {distance !== undefined && ` · Cách khoảng ${Math.round(distance)} m`}
                </Text>
              </View>
              <RequestStatusBadge request={request} label={request.status === 'in_progress' ? 'Đang giúp' : undefined} />
            </View>
            {completion && <PrimaryButton label={completion === 'complete' ? 'Xác nhận đã hoàn thành' : 'Tôi đã giúp xong'}
              onPress={pressCompletion} disabled={busy} busy={settling.isLoading || helping.isLoading} />}
          </View>
        )}
        <FlatList
          inverted
          data={entries}
          contentContainerStyle={styles.messages}
          keyExtractor={(item) => String(item.id)}
          keyboardShouldPersistTaps="handled"
          renderItem={({ item }) => {
            const outgoing = item.sender.id === actor.id;
            return (
              <View style={[styles.message, outgoing && styles.outgoing]}>
                {!outgoing && item.sender.id !== peer?.id && <Text style={styles.caption}>{item.sender.display_name}</Text>}
                <Text style={[styles.bubble, outgoing && styles.sentBubble]}>{item.text}</Text>
                <Text style={styles.time}>{requestTime.format(new Date(item.created_at))}</Text>
              </View>
            );
          }}
          ListFooterComponent={visible && messages.hasNextPage ? (
            <PrimaryButton label={messages.isFetchNextPageError ? 'Thử tải lại tin nhắn cũ' : 'Tải tin nhắn cũ hơn'}
              onPress={() => void messages.fetchNextPage()} disabled={messages.isFetching && !messages.isFetchingNextPage}
              busy={messages.isFetchingNextPage} compact />
          ) : undefined}
          ListEmptyComponent={denied || (checkingAccess && messages.isError) ? (
            <View style={styles.state}>
              <Text accessibilityRole="alert" style={styles.caption}>Chưa xem được cuộc trò chuyện này. Quyền truy cập có thể đã thay đổi.</Text>
              {!preview && <PrimaryButton label="Thử lại" onPress={refresh} dark compact />}
            </View>
          ) : waiting ? <ActivityIndicator accessibilityLabel="Đang tải cuộc trò chuyện" color={authColors.primary} /> : (
            <Text style={styles.caption}>Chưa có tin nhắn.</Text>
          )}
        />
        {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
        {canSend ? (
          <View style={styles.composer}>
            <TextInput accessibilityLabel="Tin nhắn" multiline value={draft} editable={!busy} onChangeText={setDraft}
              placeholder="Nhập tin nhắn…" placeholderTextColor={authColors.muted} style={styles.input} />
            <Pressable accessibilityRole="button" accessibilityLabel="Gửi tin nhắn" accessibilityState={{ disabled: busy, busy: sending.isLoading }}
              disabled={busy} onPress={() => void submit()} style={[styles.send, busy && styles.disabled]}>
              {sending.isLoading ? <ActivityIndicator color={authColors.white} /> : (
                <Image source={require('../../../assets/communications/send.svg')} style={styles.sendIcon} />
              )}
            </Pressable>
          </View>
        ) : visible && <Text style={[styles.caption, styles.readOnly]}>Cuộc trò chuyện ở chế độ chỉ đọc.</Text>}
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { backgroundColor: authColors.darkBlue, flex: 1 },
  screen: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  summary: { alignSelf: 'center', backgroundColor: '#F2F3FA', borderRadius: 16, gap: 12, marginTop: 20, maxWidth: 540, padding: 16, width: '88%' },
  summaryRow: { alignItems: 'center', flexDirection: 'row', gap: 10 },
  summaryText: { flex: 1, gap: 4 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 16, lineHeight: 21 },
  caption: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 13, lineHeight: 18 },
  messages: { alignSelf: 'center', gap: 10, maxWidth: 560, padding: 20, width: '100%' },
  message: { alignItems: 'flex-start', alignSelf: 'flex-start', gap: 3, maxWidth: '82%' },
  outgoing: { alignItems: 'flex-end', alignSelf: 'flex-end' },
  bubble: { backgroundColor: '#F2F3FA', borderRadius: 16, borderBottomLeftRadius: 4, color: authColors.ink, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 23, overflow: 'hidden', paddingHorizontal: 14, paddingVertical: 10 },
  sentBubble: { backgroundColor: authColors.darkBlue, borderBottomLeftRadius: 16, borderBottomRightRadius: 4, color: authColors.white },
  time: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 11 },
  state: { gap: 10 },
  error: { alignSelf: 'center', color: authColors.error, fontFamily: authFonts.regular, fontSize: 14, maxWidth: 560, paddingHorizontal: 20, width: '100%' },
  composer: { alignItems: 'flex-end', alignSelf: 'center', flexDirection: 'row', gap: 10, maxWidth: 560, padding: 20, width: '100%' },
  input: { borderColor: authColors.border, borderRadius: 24, borderWidth: 1, color: authColors.ink, flex: 1, fontFamily: authFonts.regular, fontSize: 14, maxHeight: 120, minHeight: 48, paddingHorizontal: 16, paddingVertical: 12 },
  send: { alignItems: 'center', backgroundColor: '#1177C1', borderRadius: 24, height: 48, justifyContent: 'center', width: 48 },
  sendIcon: { width: 22, height: 22 },
  disabled: { opacity: 0.65 },
  readOnly: { padding: 16, textAlign: 'center' },
});
