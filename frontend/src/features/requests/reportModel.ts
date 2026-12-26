import { cleanRequestText } from './requestDraft.ts';
import type { HelpRequest, ReportBody, ReportReason } from './requestsApi';

type ReportTarget = {
  status: HelpRequest['status'];
  requester: Pick<HelpRequest['requester'], 'id'>;
  helper: Pick<NonNullable<HelpRequest['helper']>, 'id'> | null;
};

export type ReportReasonOption = {
  code: ReportReason;
  label: string;
  recommended?: boolean;
};

export const maxEvidenceMessages = 20;

const baseReasons: readonly ReportReasonOption[] = [
  { code: 'no_show', label: 'Không đến điểm hẹn' },
  { code: 'harassment', label: 'Quấy rối' },
  { code: 'academic_integrity', label: 'Vi phạm liêm chính học thuật' },
  { code: 'other', label: 'Lý do khác' },
];

const missingConfirmationReason: ReportReasonOption = {
  code: 'missing_confirmation',
  label: 'Người gửi chưa xác nhận hoàn thành',
};

function isValidMessageId(id: number) {
  return Number.isSafeInteger(id) && id >= 1;
}

function normalizeMessageIds(ids: readonly number[], max = maxEvidenceMessages): number[] {
  const unique = new Set<number>();
  for (const id of ids) {
    if (!isValidMessageId(id)) continue;
    unique.add(id);
  }
  return [...unique].sort((a, b) => a - b).slice(0, max);
}

export function canReportRequest(request: ReportTarget | null | undefined, signedInId: number): boolean {
  if (!request || request.helper === null) return false;
  return request.requester.id === signedInId || request.helper.id === signedInId;
}

export function availableReportReasons(request: ReportTarget | null | undefined, signedInId: number): ReportReasonOption[] {
  const isHelper = request?.helper?.id === signedInId;
  if (!isHelper) return [...baseReasons];

  if (request.status === 'awaiting_confirmation') {
    return [{ ...missingConfirmationReason, recommended: true }, ...baseReasons];
  }

  return [baseReasons[0], { ...missingConfirmationReason }, ...baseReasons.slice(1)];
}

export function reportBlocksSettlement(request: ReportTarget | null | undefined, signedInId: number, reasonCode: ReportReason): boolean {
  if (!request || request.helper === null || !canReportRequest(request, signedInId)) return false;
  if (reasonCode === 'no_show' && request.status === 'in_progress') return true;
  if (reasonCode === 'missing_confirmation' && request.status === 'awaiting_confirmation' && request.helper.id === signedInId) {
    return true;
  }
  return false;
}

export function toggleEvidenceMessageId(selectedIds: readonly number[], messageId: number, max = maxEvidenceMessages): number[] {
  const current = normalizeMessageIds(selectedIds, max);
  if (!isValidMessageId(messageId)) return current;
  if (current.includes(messageId)) return current.filter((id) => id !== messageId);
  if (current.length >= max) return current;
  return [...current, messageId].sort((a, b) => a - b);
}

export function buildReportPayload(
  reasonCode: ReportReason,
  reasonText: string,
  selectedMessageIds: readonly number[] = [],
): { body: ReportBody } | { error: string } {
  const reason = cleanRequestText(reasonText);
  if (!reason || [...reason].length > 1000 || reason.includes('\0')) {
    return { error: 'Nhập nội dung báo cáo từ 1 đến 1.000 ký tự.' };
  }

  const messageIds = normalizeMessageIds(selectedMessageIds, maxEvidenceMessages);
  return {
    body: {
      reason_code: reasonCode,
      reason,
      ...(messageIds.length > 0 ? { message_ids: messageIds } : {}),
    },
  };
}
