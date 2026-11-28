import { useState, type ReactNode } from 'react'
import { Modal, Pressable, ScrollView, StyleSheet, Text, TextInput, View, type TextInputProps } from 'react-native'
import { SafeAreaView } from 'react-native-safe-area-context'
import { colors, size } from './theme'

type Variant = 'primary' | 'secondary' | 'stop' | 'quiet'

export function BigButton(props: {
  label: string
  onPress: () => void
  variant?: Variant
  disabled?: boolean
  hint?: string
  sublabel?: string
}) {
  const v = props.variant ?? 'primary'
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={props.label}
      accessibilityHint={props.hint}
      accessibilityState={{ disabled: !!props.disabled }}
      disabled={props.disabled}
      onPress={props.onPress}
      style={({ pressed }) => [s.button, s[v], pressed && s.pressed, props.disabled && s.disabled]}
    >
      <Text style={[s.buttonText, v === 'secondary' || v === 'quiet' ? s.textDark : s.textLight]}>{props.label}</Text>
      {props.sublabel ? (
        <Text style={[s.subText, v === 'secondary' || v === 'quiet' ? s.textMuted : s.textLight]}>{props.sublabel}</Text>
      ) : null}
    </Pressable>
  )
}

export function TextLink({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={s.link} hitSlop={8}>
      <Text style={s.linkText}>{label}</Text>
    </Pressable>
  )
}

export function Field(props: TextInputProps & { label: string; hint?: string }) {
  const { label, hint, ...input } = props
  return (
    <View style={s.field}>
      <Text style={s.label}>{label}</Text>
      <TextInput accessibilityLabel={label} accessibilityHint={hint} placeholderTextColor={colors.muted} style={s.input} {...input} />
      {hint ? <Text style={s.hint}>{hint}</Text> : null}
    </View>
  )
}

export function Message({ text, tone = 'info' }: { text: string; tone?: 'info' | 'error' | 'ok' }) {
  return (
    <View accessibilityLiveRegion="polite" style={[s.message, tone === 'error' ? s.msgError : tone === 'ok' ? s.msgOk : s.msgInfo]}>
      <Text style={s.messageText}>{text}</Text>
    </View>
  )
}

const HELP = [
  ['Apa yang dibagikan?', 'Saat Anda berjualan, aplikasi mengirim area perkiraan sekitar 250 meter, bukan titik persis. Saat mangkal, area dikirim sekali saja.'],
  ['Siapa yang melihat?', 'Bawaan: hanya warga yang mengikuti Anda. Pilihan "Semua orang di sekitar" terbuka setelah tim menyetujui akun Anda.'],
  ['Kapan berhenti?', 'Saat Anda menekan Jeda atau Selesai. Sesi juga berhenti sendiri setelah waktu habis. Catatan perjalanan rinci dihapus begitu sesi selesai.'],
  ['Apa yang Anda lihat?', 'Hanya jumlah pengikut di sekitar Anda. Nama dan alamat warga tidak pernah ditampilkan.'],
  ['Tanpa komisi', 'KAKILIMA tidak memotong penjualan dan tidak memberi peringkat.'],
]

/** Every screen has a top bar with KAKILIMA and a "Bantuan" button. */
export function Screen(props: { title?: string; intro?: string; children: ReactNode; footer?: ReactNode; helpTopic?: string }) {
  const [help, setHelp] = useState(false)
  return (
    <SafeAreaView style={s.safe} edges={['top', 'bottom']}>
      <View style={s.bar}>
        <Text style={s.brand} accessibilityRole="header">
          KAKILIMA
        </Text>
        <Pressable accessibilityRole="button" accessibilityLabel="Bantuan" onPress={() => setHelp(true)} style={s.helpButton}>
          <Text style={s.helpButtonText}>Bantuan</Text>
        </Pressable>
      </View>
      <View style={s.rule} />
      <ScrollView contentContainerStyle={s.body} keyboardShouldPersistTaps="handled">
        {props.title ? (
          <Text style={s.title} accessibilityRole="header">
            {props.title}
          </Text>
        ) : null}
        {props.intro ? <Text style={s.intro}>{props.intro}</Text> : null}
        {props.children}
      </ScrollView>
      {props.footer ? <View style={s.footer}>{props.footer}</View> : null}
      <Modal visible={help} animationType="none" onRequestClose={() => setHelp(false)}>
        <SafeAreaView style={s.safe}>
          <ScrollView contentContainerStyle={s.body}>
            <Text style={s.title} accessibilityRole="header">
              Bantuan
            </Text>
            {props.helpTopic ? <Text style={s.intro}>{props.helpTopic}</Text> : null}
            {HELP.map(([q, a]) => (
              <View key={q} style={s.helpItem}>
                <Text style={s.helpQ}>{q}</Text>
                <Text style={s.helpA}>{a}</Text>
              </View>
            ))}
          </ScrollView>
          <View style={s.footer}>
            <BigButton label="Tutup bantuan" variant="secondary" onPress={() => setHelp(false)} />
          </View>
        </SafeAreaView>
      </Modal>
    </SafeAreaView>
  )
}

export const s = StyleSheet.create({
  safe: { flex: 1, backgroundColor: colors.chalk },
  bar: { backgroundColor: colors.blue, flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingLeft: 16 },
  rule: { height: 4, backgroundColor: colors.yellow },
  brand: { color: colors.white, fontSize: 22, fontWeight: '900', letterSpacing: 0.5 },
  helpButton: { minHeight: 52, minWidth: 96, paddingHorizontal: 16, justifyContent: 'center', alignItems: 'center' },
  helpButtonText: { color: colors.white, fontSize: size.body, fontWeight: '700', textDecorationLine: 'underline' },
  body: { padding: 20, paddingBottom: 32, gap: 14 },
  footer: { paddingHorizontal: 20, paddingVertical: 12, borderTopWidth: 1, borderTopColor: colors.line, backgroundColor: colors.white, gap: 10 },
  title: { fontSize: size.title, fontWeight: '800', color: colors.ink },
  intro: { fontSize: size.body, color: colors.ink, lineHeight: 26 },
  button: { minHeight: size.touch, borderRadius: 8, paddingHorizontal: 18, paddingVertical: 12, justifyContent: 'center', alignItems: 'center', borderWidth: 3 },
  primary: { backgroundColor: colors.blue, borderColor: colors.blue },
  secondary: { backgroundColor: colors.white, borderColor: colors.blue },
  stop: { backgroundColor: colors.red, borderColor: colors.red },
  quiet: { backgroundColor: 'transparent', borderColor: colors.line },
  pressed: { opacity: 0.8 },
  disabled: { opacity: 0.5 },
  buttonText: { fontSize: size.button, fontWeight: '800', textAlign: 'center' },
  subText: { fontSize: size.small, marginTop: 4, textAlign: 'center' },
  textLight: { color: colors.white },
  textDark: { color: colors.ink },
  textMuted: { color: colors.muted },
  link: { minHeight: 48, justifyContent: 'center' },
  linkText: { fontSize: size.body, color: colors.blue, fontWeight: '700', textDecorationLine: 'underline' },
  field: { gap: 6 },
  label: { fontSize: size.body, fontWeight: '700', color: colors.ink },
  input: { minHeight: 56, borderWidth: 2, borderColor: colors.ink, borderRadius: 8, paddingHorizontal: 14, fontSize: size.body, color: colors.ink, backgroundColor: colors.white },
  hint: { fontSize: size.small, color: colors.muted },
  message: { padding: 14, borderLeftWidth: 6 },
  msgInfo: { backgroundColor: '#E6EDF8', borderLeftColor: colors.blue },
  msgError: { backgroundColor: '#FBE9E6', borderLeftColor: colors.red },
  msgOk: { backgroundColor: '#E8F1EC', borderLeftColor: colors.green },
  messageText: { fontSize: size.body, color: colors.ink, lineHeight: 25 },
  helpItem: { gap: 4, paddingVertical: 6 },
  helpQ: { fontSize: size.body, fontWeight: '800', color: colors.ink },
  helpA: { fontSize: size.body, color: colors.ink, lineHeight: 26 },
})
