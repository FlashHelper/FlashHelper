import type { ConfigContext, ExpoConfig } from 'expo/config';

export default function appConfig({ config }: ConfigContext): Partial<ExpoConfig> {
  const iosClientId = process.env.EXPO_PUBLIC_GOOGLE_IOS_CLIENT_ID?.trim();
  const clientSuffix = '.apps.googleusercontent.com';

  if (!iosClientId?.endsWith(clientSuffix)) return config;

  return {
    ...config,
    plugins: [
      ...(config.plugins ?? []),
      ['@react-native-google-signin/google-signin', {
        iosUrlScheme: `com.googleusercontent.apps.${iosClientId.slice(0, -clientSuffix.length)}`,
      }],
    ],
  };
}
