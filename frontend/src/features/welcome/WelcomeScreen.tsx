import { ScrollView, StyleSheet, Text } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { apiBaseUrl, apiConfigError } from '@/config/env';

export function WelcomeScreen() {
  return (
    <SafeAreaView style={styles.screen}>
      <ScrollView contentContainerStyle={styles.content}>
        <Text accessibilityRole="header" style={styles.title}>
          FlashHelper
        </Text>
        <Text style={styles.description}>
          Kết nối sinh viên HCMUT để nhờ và hỗ trợ các việc nhỏ tại cơ sở Đông Hòa.
        </Text>
        {apiBaseUrl === null && __DEV__ && <Text style={styles.error}>{apiConfigError}</Text>}
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: {
    flex: 1,
    backgroundColor: '#F3F7F5',
  },
  content: {
    flexGrow: 1,
    justifyContent: 'center',
    gap: 12,
    padding: 24,
  },
  title: {
    color: '#153A35',
    fontSize: 42,
    fontWeight: '700',
  },
  description: {
    color: '#305650',
    fontSize: 17,
    lineHeight: 26,
    maxWidth: 420,
  },
  error: {
    color: '#8C2B20',
    fontSize: 15,
    lineHeight: 22,
  },
});
