import { Image } from 'expo-image';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';

type LoginScreenProps = {
  onSignIn: () => void;
  loading: boolean;
  error: string | null;
};

export function LoginScreen({ onSignIn, loading, error }: LoginScreenProps) {
  return (
    <SafeAreaView style={styles.screen}>
      <ScrollView contentContainerStyle={styles.scroll}>
        <View style={styles.content}>
          <Text accessibilityRole="header" style={styles.title}>Bắt đầu</Text>
          <Text style={styles.subtitle}>Chào mừng trở lại !</Text>
          <Image
            accessible
            accessibilityLabel="Cổng Trường Đại học Bách Khoa"
            source={require('../../../assets/onboarding/hcmut.png')}
            style={styles.photo}
            contentFit="cover"
          />
          <View style={styles.actions}>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Đăng nhập với tài khoản HCMUT"
              accessibilityState={{ busy: loading, disabled: loading }}
              disabled={loading}
              onPress={onSignIn}
              style={({ pressed }) => [styles.googleButton, pressed && styles.pressed]}
            >
              {loading ? <ActivityIndicator color={authColors.darkBlue} /> : (
                <>
                  <Image source={require('../../../assets/onboarding/google.png')} style={styles.googleLogo} />
                  <Text style={styles.buttonText}>Đăng nhập với tài khoản HCMUT</Text>
                </>
              )}
            </Pressable>
            <Text style={styles.note}>Ứng dụng dành cho Sinh viên HCMUT</Text>
            {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
          </View>
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.white, flex: 1 },
  scroll: { flexGrow: 1 },
  content: { alignSelf: 'center', flex: 1, maxWidth: 480, paddingBottom: 52, paddingHorizontal: 30, paddingTop: 67, width: '100%' },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 36, letterSpacing: -1.6, lineHeight: 46 },
  subtitle: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 24, letterSpacing: -0.8, lineHeight: 34, marginTop: 16 },
  photo: { aspectRatio: 315 / 238, marginTop: 45, width: '100%' },
  actions: { alignSelf: 'center', flex: 1, justifyContent: 'flex-end', maxWidth: 296, paddingTop: 36, width: '100%' },
  googleButton: {
    alignItems: 'center', backgroundColor: '#F3F6F8', borderRadius: 16, flexDirection: 'row', gap: 10,
    justifyContent: 'center', minHeight: 56, paddingHorizontal: 16, paddingVertical: 12,
  },
  pressed: { backgroundColor: '#E6EDF1' },
  googleLogo: { height: 16, width: 16 },
  buttonText: { color: '#171717', flexShrink: 1, fontFamily: authFonts.bold, fontSize: 14, letterSpacing: -0.4, lineHeight: 20, textAlign: 'center' },
  note: { color: authColors.muted, fontFamily: authFonts.medium, fontSize: 13, letterSpacing: -0.2, lineHeight: 20, marginTop: 24, textAlign: 'center' },
  error: { color: authColors.error, fontFamily: authFonts.regular, marginTop: 12, textAlign: 'center' },
});
