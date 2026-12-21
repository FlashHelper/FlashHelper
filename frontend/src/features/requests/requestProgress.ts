import type { HelpRequest, RequestStatus } from './requestsApi';

export const statusLabels: Record<RequestStatus, string> = {
  open: 'Đang chờ người nhận',
  in_progress: 'Đang được hỗ trợ',
  awaiting_confirmation: 'Đang chờ xác nhận',
  completed: 'Đã hoàn thành',
  cancelled: 'Đã hủy',
  expired: 'Đã hết hạn',
  disputed: 'Đang xử lý báo cáo',
};

export function requesterActions(status: RequestStatus) {
  const complete = status === 'in_progress' || status === 'awaiting_confirmation';
  return { complete, cancel: complete || status === 'open' };
}

type Participants = Pick<HelpRequest, 'requester' | 'helper' | 'status'>;

export function helperActions(request: Participants, actorId: number) {
  const helping = request.helper?.id === actorId && request.status === 'in_progress';
  return {
    accept: request.requester.id !== actorId && request.status === 'open' && request.helper === null,
    'mark-done': helping,
    withdraw: helping,
  };
}

export function chatPeer(request: Participants, actorId: number) {
  if (request.requester.id === actorId) return request.helper;
  if (request.helper?.id === actorId) return request.requester;
  return null;
}

export function canSendChat(request: Participants, actorId: number) {
  return chatPeer(request, actorId) !== null && (request.status === 'in_progress' || request.status === 'awaiting_confirmation');
}

export function chatCompletionAction(request: Participants, actorId: number) {
  if (chatPeer(request, actorId) === null) return undefined;
  if (request.requester.id === actorId && requesterActions(request.status).complete) return 'complete';
  if (helperActions(request, actorId)['mark-done']) return 'mark-done';
  return undefined;
}

export function remainingMinutes(expiresAt: string, now: number) {
  return Math.max(0, Math.ceil((Date.parse(expiresAt) - now) / 60_000));
}
