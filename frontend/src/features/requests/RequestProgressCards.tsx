import { Image } from 'expo-image';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { displayInitials } from '@/features/auth/profileForm';
import { authColors, authFonts } from '@/ui/authStyles';
import type { PublicUser } from './requestsApi';

export const requestTime = new Intl.DateTimeFormat('vi-VN', { hour: '2-digit', minute: '2-digit' });

type Step = { label: string; time: string | null; active?: boolean };

export function RequestTimeline({ title, steps }: {
  title: string;
  steps: Step[];
}) {
  return (
    <View style={styles.card}>
      <Text accessibilityRole="header" style={styles.title}>{title}</Text>
      {steps.map(({ label, time, active }, index) => (
        <View key={index} style={styles.step}>
          {index < steps.length - 1 && <View style={[styles.stepLine, time && styles.done]} />}
          <View style={[styles.stepIcon, time && styles.done, active && styles.active]}>
            {time && <Image source={require('../../../assets/communications/check.svg')}
              tintColor={authColors.white} style={styles.check} />}
          </View>
          <View style={styles.flex}>
            <Text style={time || active ? styles.label : styles.text}>{label}</Text>
            {time && <Text style={styles.text}>{requestTime.format(new Date(time))}</Text>}
          </View>
        </View>
      ))}
    </View>
  );
}

export function RequestPersonCard({ person, role, onChat, chatDisabled }: {
  person: PublicUser;
  role?: string;
  onChat: () => void;
  chatDisabled?: boolean;
}) {
  return (
    <View style={[styles.card, styles.person]}>
      <View style={styles.avatar}><Text style={styles.label}>{displayInitials(person.display_name)}</Text></View>
      <View style={styles.flex}>
        <Text style={styles.label}>{person.display_name}{role && ` (${role})`}</Text>
        {person.is_verified && <Text style={styles.verified}>✓ Email HCMUT</Text>}
      </View>
      <Pressable accessibilityRole="button" accessibilityLabel="Mở trò chuyện" accessibilityState={{ disabled: chatDisabled }}
        disabled={chatDisabled} onPress={onChat} style={styles.chatButton}>
        <Image source={require('../../../assets/communications/message.svg')} tintColor={authColors.white} style={styles.chat} />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderColor: authColors.border, borderRadius: 16, borderWidth: 1, gap: 12, padding: 16 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 16 },
  label: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14 },
  text: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 20 },
  step: { alignItems: 'flex-start', flexDirection: 'row', gap: 12, minHeight: 34 },
  stepLine: { backgroundColor: '#D4D5E1', bottom: -12, left: 10, position: 'absolute', top: 22, width: 2 },
  stepIcon: { alignItems: 'center', backgroundColor: '#D4D5E1', borderRadius: 11, height: 22, justifyContent: 'center', width: 22 },
  done: { backgroundColor: '#228B22' },
  active: { backgroundColor: authColors.primary },
  check: { width: 14, height: 14 },
  flex: { flex: 1 },
  person: { alignItems: 'center', flexDirection: 'row' },
  avatar: { alignItems: 'center', backgroundColor: '#E6E8FA', borderRadius: 22, height: 44, justifyContent: 'center', width: 44 },
  verified: { alignSelf: 'flex-start', backgroundColor: '#E4F1FB', borderRadius: 8, color: '#075E97', fontFamily: authFonts.medium, fontSize: 12, marginTop: 6, overflow: 'hidden', padding: 5 },
  chatButton: { alignItems: 'center', backgroundColor: authColors.primary, borderRadius: 22, height: 44, justifyContent: 'center', width: 44 },
  chat: { width: 20, height: 20 },
});
