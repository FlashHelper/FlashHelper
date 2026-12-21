import * as Sentry from '@sentry/react-native';
import { PostHog } from 'posthog-react-native';

import {
  sanitizeAnalyticsProperties,
  type AnalyticsEventName,
  type AnalyticsScalar,
} from './analyticsEvents';

const sentryDsn = process.env.EXPO_PUBLIC_SENTRY_DSN?.trim() || '';
const posthogToken = process.env.EXPO_PUBLIC_POSTHOG_API_KEY?.trim() || '';
const posthogHost = process.env.EXPO_PUBLIC_POSTHOG_HOST?.trim() || 'https://us.i.posthog.com';

let sentryInitialized = false;

export function initSentry(): void {
  if (sentryInitialized || !sentryDsn) return;
  sentryInitialized = true;

  Sentry.init({
    dsn: sentryDsn,
    enabled: !__DEV__,
    sendDefaultPii: false,
    beforeSend(event) {
      // Never attach personal identifiers or request bodies to crash reports.
      delete event.user;
      if (event.request) {
        delete event.request.data;
        delete event.request.headers;
        delete event.request.cookies;
      }
      return event;
    },
  });
}

export const posthogClient = posthogToken
  ? new PostHog(posthogToken, {
    host: posthogHost,
    disabled: __DEV__,
    enableSessionReplay: false,
    captureAppLifecycleEvents: true,
    personProfiles: 'never',
  })
  : null;

export function trackEvent(
  event: AnalyticsEventName,
  properties?: Record<string, AnalyticsScalar>,
): void {
  if (!posthogClient || __DEV__) return;
  posthogClient.capture(event, sanitizeAnalyticsProperties(properties));
}
