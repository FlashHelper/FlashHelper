import type { AppNotification } from './notificationsApi';

export function getPreviewNotifications(nearbyId: number | null, activeId: number | null, closedId: number | null): AppNotification[] {
  const now = new Date();
  const yesterday = new Date(now);
  yesterday.setDate(yesterday.getDate() - 1);
  return [
    { id: 1, type: 'nearby_request', title: 'Có yêu cầu hỗ trợ gần bạn', body: 'Một người dùng vừa đăng yêu cầu ở khu vực gần bạn.', request_id: nearbyId, read_at: null, created_at: now.toISOString() },
    { id: 2, type: 'new_message', title: 'Tin nhắn mới', body: 'Bạn có tin nhắn mới trong một yêu cầu hỗ trợ.', request_id: activeId, read_at: null, created_at: now.toISOString() },
    { id: 3, type: 'request_completed', title: 'Yêu cầu đã hoàn thành', body: 'Yêu cầu hỗ trợ đã được xác nhận hoàn thành.', request_id: closedId, read_at: yesterday.toISOString(), created_at: yesterday.toISOString() },
    { id: 4, type: 'points_received', title: 'Bạn đã nhận 10 điểm', body: 'Điểm đã được cộng sau khi người gửi xác nhận.', request_id: null, read_at: yesterday.toISOString(), created_at: yesterday.toISOString() },
  ];
}
