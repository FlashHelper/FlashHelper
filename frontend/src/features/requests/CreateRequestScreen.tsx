import { usePreventRemove } from '@react-navigation/native';
import { useEffect, useRef, useState } from 'react';
import { KeyboardAvoidingView, Platform, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { trackEvent } from '@/config/telemetry';
import { previewLocations } from '@/features/home/previewData';
import { locationsApi } from '@/features/locations/locationsApi';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { CategoryChips } from './CategoryChips';
import { RequestField, RequestLocationStep, RequestReview } from './RequestCreationSteps';
import { createSubmission, prepareRequest, type CreateRequest, type RequestDraft } from './requestDraft';
import { requestsApi } from './requestsApi';

type Props = {
  identity: string;
  onPreviewCreate?: (body: CreateRequest, locationName: string) => number | { error: string };
  onCreated: (id: number) => void;
  onSessionExpired: () => void;
};

const initialDraft: RequestDraft = { title: '', description: '', category: 'small_task', minutes: '', locationId: null, meetingDetails: '' };

const creationErrors: Record<string, string> = {
  ACADEMIC_CONTENT_PROHIBITED: 'Nội dung yêu cầu không phù hợp với quy định về liêm chính học thuật.',
  ACTIVE_REQUEST_LIMIT: 'Bạn đang có 3 yêu cầu hoạt động.',
  INSUFFICIENT_POINTS: 'Bạn cần ít nhất 10 điểm để tạo yêu cầu.',
  PROFILE_INCOMPLETE: 'Hãy hoàn tất hồ sơ trước khi tạo yêu cầu.',
  INVALID_INPUT: 'Kiểm tra nội dung hoặc chọn lại địa điểm hỗ trợ.',
  IDEMPOTENCY_CONFLICT: 'Lần gửi này xung đột với một yêu cầu trước đó.',
};

export function CreateRequestScreen({ identity, onPreviewCreate, onCreated, onSessionExpired }: Props) {
  const [draft, setDraft] = useState(initialDraft);
  const [step, setStep] = useState<'form' | 'location' | 'review'>('form');
  const [review, setReview] = useState<{ body: CreateRequest; locationName: string }>();
  const [error, setError] = useState<string | null>(null);
  const [createdId, setCreatedId] = useState<number | null>(null);
  const lastSubmission = useRef<ReturnType<typeof createSubmission>>(undefined);
  const pending = useRef(false);
  const [createRequest, creation] = requestsApi.useCreateRequestMutation();
  const locations = locationsApi.useGetLocationsQuery(undefined, { skip: !!onPreviewCreate, refetchOnMountOrArgChange: true });
  const catalog = onPreviewCreate ? previewLocations : locations.data?.items ?? [];
  const location = catalog.find((item) => item.id === draft.locationId);

  usePreventRemove(creation.isLoading || (step !== 'form' && createdId === null), () => {
    if (!pending.current) {
      setError(null);
      setStep('form');
    }
  });

  useEffect(() => {
    if (isUnauthorized(locations.error)) onSessionExpired();
  }, [locations.error, onSessionExpired]);

  useEffect(() => {
    if (createdId !== null && !creation.isLoading) onCreated(createdId);
  }, [createdId, creation.isLoading, onCreated]);

  function edit(change: Partial<RequestDraft>) {
    setDraft((current) => ({ ...current, ...change }));
    setError(null);
  }

  async function send({ body, locationName }: NonNullable<typeof review>) {
    if (pending.current) return;
    setError(null);
    if (onPreviewCreate) {
      const result = onPreviewCreate(body, locationName);
      if (typeof result === 'number') setCreatedId(result);
      else setError(result.error);
      return;
    }

    const submission = createSubmission(body, lastSubmission.current);
    lastSubmission.current = submission;
    pending.current = true;
    try {
      const request = await createRequest({ body, key: submission.key }).unwrap();
      trackEvent('request_created', { category: body.category });
      setCreatedId(request.id);
    } catch (e) {
      if (isUnauthorized(e)) onSessionExpired();
      else {
        const code = apiErrorCode(e);
        setError(typeof code === 'string' && Object.hasOwn(creationErrors, code)
          ? creationErrors[code]
          : 'Chưa gửi được yêu cầu. Hãy thử lại với nội dung hiện tại.');
      }
    } finally {
      pending.current = false;
    }
  }

  function openReview() {
    setError(null);
    const result = prepareRequest({ ...draft, locationId: location?.id ?? null });
    if ('error' in result || !location) {
      setError('error' in result ? result.error : 'Chọn địa điểm hỗ trợ ở Đông Hòa.');
      return;
    }
    setReview({ body: result.body, locationName: location.name });
    setStep('review');
  }

  const busy = creation.isLoading || createdId !== null;

  return (
    <SafeAreaView edges={['bottom', 'left', 'right']} style={styles.screen}>
      <KeyboardAvoidingView style={styles.screen} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <ScrollView key={step} contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
          {step === 'location' ? (
            <RequestLocationStep items={catalog} initialId={draft.locationId} initialDetails={draft.meetingDetails}
              loading={locations.isLoading} failed={locations.isError} onRetry={() => void locations.refetch()}
              onConfirm={(locationId, meetingDetails) => { edit({ locationId, meetingDetails }); setStep('form'); }} />
          ) : step === 'review' && review ? (
            <RequestReview {...review} identity={identity} busy={busy} error={error}
              onEdit={() => { setError(null); setStep('form'); }} onSend={() => void send(review)} />
          ) : (
            <>
              <Text accessibilityRole="header" style={styles.title}>Tạo yêu cầu</Text>
              <RequestField label="Tiêu đề *" placeholder="Nhập tiêu đề yêu cầu" value={draft.title} onChangeText={(title) => edit({ title })} editable={!busy} />
              <RequestField label="Mô tả" placeholder="Mô tả nội dung yêu cầu…" value={draft.description} onChangeText={(description) => edit({ description })} multiline editable={!busy} />
              <View style={styles.field}>
                <Text style={styles.label}>Địa điểm hỗ trợ *</Text>
                <Pressable accessibilityRole="button" disabled={busy} onPress={() => setStep('location')} style={styles.input}>
                  <Text style={styles.inputText}>{location?.name ?? 'Chọn địa điểm ở Đông Hòa'} ▾</Text>
                </Pressable>
              </View>
              <View style={styles.field} pointerEvents={busy ? 'none' : 'auto'}>
                <Text style={styles.label}>Loại việc</Text>
                <CategoryChips selected={draft.category} onSelect={(category) => edit({ category })} />
              </View>
              <RequestField label="Thời gian dự kiến (phút)" value={draft.minutes} onChangeText={(minutes) => edit({ minutes })}
                placeholder="10" keyboardType="number-pad" editable={!busy} />
              {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
              <PrimaryButton label="Kiểm tra trước khi gửi" busy={busy} onPress={openReview} />
            </>
          )}
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1 },
  content: { alignSelf: 'center', gap: 16, maxWidth: 560, padding: 20, width: '100%' },
  field: { gap: 6 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
  input: { borderColor: authColors.border, borderRadius: 14, borderWidth: 1, justifyContent: 'center', minHeight: 48, paddingHorizontal: 12, paddingVertical: 10 },
  inputText: { color: authColors.ink, fontFamily: authFonts.regular, fontSize: 14 },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
});
