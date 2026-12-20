import { ActivityIndicator, Pressable, StyleSheet, Text } from 'react-native';

import { authColors, authFonts } from './authStyles';

type PrimaryButtonProps = {
  label: string;
  onPress: () => void;
  disabled?: boolean;
  busy?: boolean;
  dark?: boolean;
  danger?: boolean;
  compact?: boolean;
};

export function PrimaryButton({ label, onPress, disabled = false, busy = false, dark = false, danger = false, compact = false }: PrimaryButtonProps) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: disabled || busy, busy }}
      disabled={disabled || busy}
      onPress={onPress}
      style={({ pressed }) => [styles.button, dark && styles.dark, danger && styles.danger, compact && styles.compact, (disabled || pressed) && styles.dimmed]}
    >
      {busy ? <ActivityIndicator color={authColors.white} /> : <Text style={styles.label}>{label}</Text>}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  button: {
    alignItems: 'center',
    backgroundColor: authColors.primary,
    borderRadius: 16,
    justifyContent: 'center',
    minHeight: 56,
    paddingHorizontal: 16,
    paddingVertical: 10,
  },
  dark: { backgroundColor: authColors.darkBlue },
  danger: { backgroundColor: authColors.error },
  compact: { minHeight: 44 },
  dimmed: { opacity: 0.65 },
  label: {
    color: authColors.white,
    fontFamily: authFonts.bold,
    fontSize: 14,
    letterSpacing: -0.3,
    lineHeight: 24,
    textAlign: 'center',
  },
});
