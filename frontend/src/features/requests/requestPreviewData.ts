import { previewHomeRequests, previewRequests } from '@/features/home/previewData';
import type { CreateRequest } from './requestDraft';
import { helperActions, requesterActions } from './requestProgress';
import type { HelpRequest, HelperAction, PublicUser, RequesterAction } from './requestsApi';

export function createPreviewRequest(id: number, requester: PublicUser, body: CreateRequest, locationName: string): HelpRequest {
  const now = Date.now();
  return {
    id,
    title: body.title,
    description: body.description,
    category: body.category,
    status: 'open',
    estimated_minutes: body.estimated_minutes ?? 10,
    requester: { id: requester.id, display_name: requester.display_name, is_verified: requester.is_verified },
    helper: null,
    location: { approximate_label: locationName, meeting_details: body.location.meeting_details },
    reward_points: 10,
    created_at: new Date(now).toISOString(),
    expires_at: new Date(now + 30 * 60_000).toISOString(),
    accepted_at: null,
    helper_done_at: null,
    completed_at: null,
    closed_at: null,
    notified_helper_count: 0,
  };
}

export function getPreviewRequested(requester: PublicUser): HelpRequest[] {
  const now = Date.now();
  return previewRequests.map((item, index) => {
    const body = { ...item, location: { location_id: index + 1, meeting_details: 'Gặp ở sảnh chính.' } };
    const request = createPreviewRequest(index + 10, requester, body, item.location.approximate_label);
    if (index === 0) return { ...request, notified_helper_count: 3 };
    const createdAt = new Date(now - index * 3_600_000).toISOString();
    const started = { ...request, status: 'in_progress' as const, helper: item.requester, created_at: createdAt, accepted_at: createdAt };
    return index === 1 ? started : settlePreviewRequest(started, 'complete');
  });
}

export function settlePreviewRequest(request: HelpRequest, action: RequesterAction): HelpRequest {
  if (!requesterActions(request.status)[action]) return request;
  const closedAt = new Date().toISOString();
  return {
    ...request,
    status: action === 'complete' ? 'completed' : 'cancelled',
    completed_at: action === 'complete' ? closedAt : null,
    closed_at: closedAt,
  };
}

export function getPreviewNearby(): HelpRequest[] {
  const now = Date.now();
  const created_at = new Date(now).toISOString();
  const expires_at = new Date(now + 30 * 60_000).toISOString();
  return previewHomeRequests.map((item) => ({ ...item, created_at, expires_at }));
}

export function getPreviewHelped(actor: PublicUser): HelpRequest[] {
  const now = new Date();
  const lastMonth = new Date(now.getFullYear(), now.getMonth() - 1, 20, 11);
  const helper = { id: actor.id, display_name: actor.display_name, is_verified: actor.is_verified };

  return [Date.now() - 24 * 60 * 60_000, lastMonth.getTime()].map((closedAt, index) => {
    const item = previewRequests[index];
    return {
      ...item,
      id: 30 + index,
      distance_m: undefined,
      status: 'completed',
      helper,
      created_at: new Date(closedAt - 15 * 60_000).toISOString(),
      expires_at: new Date(closedAt + 15 * 60_000).toISOString(),
      accepted_at: new Date(closedAt - 10 * 60_000).toISOString(),
      helper_done_at: new Date(closedAt - 60_000).toISOString(),
      completed_at: new Date(closedAt).toISOString(),
      closed_at: new Date(closedAt).toISOString(),
    };
  });
}

export function helpInPreview(request: HelpRequest, actor: PublicUser, action: HelperAction): HelpRequest {
  if (!helperActions(request, actor.id)[action]) return request;
  const now = new Date();

  if (action === 'accept') {
    if (Date.parse(request.expires_at) <= now.getTime()) {
      return { ...request, status: 'expired', closed_at: now.toISOString() };
    }
    return {
      ...request,
      status: 'in_progress',
      helper: { id: actor.id, display_name: actor.display_name, is_verified: actor.is_verified },
      accepted_at: now.toISOString(),
      location: { ...request.location, meeting_details: 'Gặp mình ở sảnh chính của khu vực đã chọn.' },
    };
  }
  if (action === 'mark-done') return { ...request, status: 'awaiting_confirmation', helper_done_at: now.toISOString() };

  const expired = Date.parse(request.expires_at) <= now.getTime();
  return {
    ...request,
    status: expired ? 'expired' : 'open',
    helper: null,
    accepted_at: null,
    closed_at: expired ? now.toISOString() : null,
    location: { approximate_label: request.location.approximate_label },
  };
}
