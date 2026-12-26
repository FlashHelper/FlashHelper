import { isRunningInExpoGo } from 'expo';
import { Platform } from 'react-native';

import {
  clearGoogleSessionWithSdk,
  requestGoogleIdTokenWithSdk,
  type GoogleOAuthConfig,
  type GoogleSignInSdk,
} from './googleSignInFlow';

export const isExpoGo = isRunningInExpoGo();

async function loadGoogleSignInSdk(): Promise<GoogleSignInSdk> {
  const { GoogleSignin } = await import('@react-native-google-signin/google-signin');
  return GoogleSignin;
}

function googleOAuthConfig(): GoogleOAuthConfig {
  return {
    platformOs: Platform.OS,
    webClientId: process.env.EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID,
    iosClientId: process.env.EXPO_PUBLIC_GOOGLE_IOS_CLIENT_ID,
  };
}

export async function requestGoogleIdToken(options: { reauthenticate?: boolean } = {}): Promise<string | null> {
  return requestGoogleIdTokenWithSdk(loadGoogleSignInSdk, googleOAuthConfig(), options);
}

export async function clearGoogleSession(): Promise<void> {
  if (isExpoGo) return;
  await clearGoogleSessionWithSdk(loadGoogleSignInSdk, googleOAuthConfig());
}
