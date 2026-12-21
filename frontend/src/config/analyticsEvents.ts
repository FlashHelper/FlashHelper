export const MVP_ANALYTICS_EVENTS = [
  'login_success',
  'profile_completed',
  'availability_toggled',
  'request_created',
  'request_accepted',
  'request_marked_done',
  'request_completed',
  'request_cancelled',
  'chat_message_sent',
  'report_submitted',
] as const;

export type AnalyticsEventName = (typeof MVP_ANALYTICS_EVENTS)[number];

export type AnalyticsScalar = string | number | boolean;

const ALLOWED_PROPERTIES = new Set([
  'category',
  'display_identity',
  'available',
  'reason_code',
  'has_evidence',
  'evidence_count',
  'via',
]);

// Explicitly guard against accidental PII in event payloads (email, names, meeting details, chat text).
export function sanitizeAnalyticsProperties(
  properties?: Record<string, unknown>,
): Record<string, AnalyticsScalar> | undefined {
  if (!properties) return undefined;

  const clean: Record<string, AnalyticsScalar> = {};
  for (const [key, value] of Object.entries(properties)) {
    if (!ALLOWED_PROPERTIES.has(key)) continue;
    if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
      if (typeof value === 'number' && !Number.isFinite(value)) continue;
      clean[key] = value;
    }
  }

  return Object.keys(clean).length > 0 ? clean : undefined;
}
