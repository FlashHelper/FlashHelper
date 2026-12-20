import { isRunningInExpoGo } from 'expo';
import { Platform } from 'react-native';

export const isExpoGo = isRunningInExpoGo();

export async function requestGoogleIdToken({ reauthenticate = false } = {}): Promise<string | null> {
  const webClientId = process.env.EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID?.trim();
  const iosClientId = process.env.EXPO_PUBLIC_GOOGLE_IOS_CLIENT_ID?.trim();

  if (!webClientId) throw new Error('Thiếu Web OAuth client ID trong cấu hình FlashHelper.');
  if (Platform.OS === 'ios' && !iosClientId) throw new Error('Thiếu iOS OAuth client ID trong cấu hình FlashHelper.');

  const { GoogleSignin, isSuccessResponse } = await import('@react-native-google-signin/google-signin');
  GoogleSignin.configure({ webClientId, iosClientId });
  if (Platform.OS === 'android') {
    await GoogleSignin.hasPlayServices({ showPlayServicesUpdateDialog: true });
  }

  if (reauthenticate) await GoogleSignin.signOut();

  const result = await GoogleSignin.signIn();
  if (!isSuccessResponse(result)) return null;
  if (!result.data.idToken) throw new Error('Google chưa trả về ID token. Hãy thử lại.');
  return result.data.idToken;
}
