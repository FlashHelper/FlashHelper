import { Image } from 'expo-image';
import type { ReactNode } from 'react';
import { StyleSheet, Text, View } from 'react-native';

import { authColors, authFonts } from '@/ui/authStyles';

export function MainHeader({ title, notificationBell }: { title: string; notificationBell: ReactNode }) {
  return (
    <View style={styles.header}>
      <View style={styles.left}><Image source={require('../../assets/home/category.svg')} style={styles.menu} /></View>
      <Text accessibilityRole="header" style={styles.title}>{title}</Text>
      {notificationBell}
    </View>
  );
}

const styles = StyleSheet.create({
  header: { alignItems: 'center', flexDirection: 'row', justifyContent: 'space-between', minHeight: 53, paddingBottom: 14, paddingHorizontal: 26 },
  title: { color: authColors.white, fontFamily: authFonts.bold, fontSize: 18, letterSpacing: -0.4, lineHeight: 28 },
  left: { width: 34 },
  menu: { height: 20, width: 20 },
});
