import type { AppNotification } from './notificationsApi';

export function notificationSections(items: readonly AppNotification[], now = new Date()) {
  const today: AppNotification[] = [];
  const earlier: AppNotification[] = [];
  const day = now.toDateString();
  const seen = new Set<number>();

  for (const item of items) {
    if (seen.has(item.id)) continue;
    seen.add(item.id);
    const section = new Date(item.created_at).toDateString() === day ? today : earlier;
    section.push(item);
  }

  return [
    { key: 'today', title: 'Hôm nay', data: today },
    { key: 'earlier', title: 'Trước đó', data: earlier },
  ].filter(({ data }) => data.length > 0);
}

export function unreadNotificationIds(items: readonly AppNotification[]) {
  return [...new Set(items.filter((item) => item.read_at === null).map((item) => item.id))];
}
