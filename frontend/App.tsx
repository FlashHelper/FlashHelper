import { DMSans_400Regular } from '@expo-google-fonts/dm-sans/400Regular';
import { DMSans_700Bold } from '@expo-google-fonts/dm-sans/700Bold';
import { Inter_400Regular } from '@expo-google-fonts/inter/400Regular';
import { Inter_500Medium } from '@expo-google-fonts/inter/500Medium';
import { Inter_700Bold } from '@expo-google-fonts/inter/700Bold';
import * as Sentry from '@sentry/react-native';
import { useFonts } from 'expo-font';
import { StatusBar } from 'expo-status-bar';
import { PostHogProvider } from 'posthog-react-native';
import { StyleSheet, Text, View } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { Provider } from 'react-redux';

import { initSentry, posthogClient } from '@/config/telemetry';
import { RootNavigator } from '@/navigation/RootNavigator';
import { store } from '@/store';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';

initSentry();

function CrashFallback({ resetError }: { resetError: () => void }) {
  return (
    <View style={styles.fallback}>
      <Text accessibilityRole="header" style={styles.title}>Đã xảy ra lỗi không mong muốn</Text>
      <Text style={styles.message}>FlashHelper đã ghi nhận sự cố để khắc phục. Vui lòng thử mở lại màn hình.</Text>
      <PrimaryButton label="Thử lại" onPress={resetError} dark />
    </View>
  );
}

function App() {
  const [fontsLoaded, fontError] = useFonts({
    Inter_400Regular,
    Inter_500Medium,
    Inter_700Bold,
    DMSans_400Regular,
    DMSans_700Bold,
  });

  if (!fontsLoaded && !fontError) return null;

  const content = (
    <Sentry.ErrorBoundary fallback={({ resetError }) => <CrashFallback resetError={resetError} />}>
      <Provider store={store}>
        <SafeAreaProvider>
          <StatusBar style="dark" />
          <RootNavigator />
        </SafeAreaProvider>
      </Provider>
    </Sentry.ErrorBoundary>
  );

  return posthogClient ? (
    <PostHogProvider client={posthogClient} autocapture={false}>
      {content}
    </PostHogProvider>
  ) : content;
}

export default Sentry.wrap(App);

const styles = StyleSheet.create({
  fallback: {
    alignItems: 'center',
    backgroundColor: authColors.white,
    flex: 1,
    gap: 12,
    justifyContent: 'center',
    padding: 24,
  },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 18, textAlign: 'center' },
  message: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 21, textAlign: 'center' },
});
