import AVFoundation
import SwiftUI

struct VoiceSettingsView: View {
    @EnvironmentObject private var voices: VoiceModelStore
    @State private var previewing: VoiceProvider?
    @State private var player = PocketVoicePlayer()
    @State private var synthesizer = AVSpeechSynthesizer()
    @State private var showAdvanced = false
    @State private var urlDraft = ""

    private let previewText = "Merhaba, ben Athena. Size nasıl yardımcı olabilirim?"

    var body: some View {
        Form {
            activeSection
            previewSection
            modelSection
            infoSection
        }
        .scrollContentBackground(.hidden)
        .background(AthenaTheme.groupedBg.ignoresSafeArea())
        .navigationTitle("Ses")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear {
            voices.refreshStatus()
            urlDraft = voices.baseURLString
        }
        .onDisappear {
            stopPreview()
        }
    }

    private var activeSection: some View {
        Section {
            ForEach(VoiceProvider.allCases) { provider in
                Button {
                    select(provider)
                } label: {
                    HStack(spacing: 12) {
                        Image(systemName: provider.symbol)
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(voices.selected == provider ? AthenaTheme.primary : AthenaTheme.muted)
                            .frame(width: 32, height: 32)
                            .background((voices.selected == provider ? AthenaTheme.primary : AthenaTheme.muted).opacity(0.12))
                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                        VStack(alignment: .leading, spacing: 2) {
                            Text(provider.title)
                                .foregroundStyle(AthenaTheme.text)
                            Text(provider.detail)
                                .font(.caption)
                                .foregroundStyle(AthenaTheme.muted)
                                .multilineTextAlignment(.leading)
                        }
                        Spacer()
                        if voices.selected == provider {
                            Image(systemName: "checkmark.circle.fill")
                                .foregroundStyle(AthenaTheme.primary)
                        } else {
                            Image(systemName: "circle")
                                .foregroundStyle(AthenaTheme.faint)
                        }
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
            }
        } header: {
            Text("Aktif ses")
        } footer: {
            if voices.needsDownloadForSelection {
                Text("Seçilen ses için model indirilmedi. Model inene kadar iOS sistem sesi kullanılır.")
            } else if voices.selected.needsModel {
                Text("Konuşmalar tamamen cihaz üzerinde üretilir, internete ses gönderilmez.")
            } else {
                Text("Apple'ın Türkçe sistem sesi kullanılır.")
            }
        }
    }

    private var previewSection: some View {
        Section("Önizleme") {
            ForEach(VoiceProvider.allCases) { provider in
                HStack(spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(provider.title)
                        Text(provider.needsModel ? "Model sesi" : "Sistem sesi")
                            .font(.caption)
                            .foregroundStyle(AthenaTheme.muted)
                    }
                    Spacer()
                    Button {
                        togglePreview(provider)
                    } label: {
                        Image(systemName: previewing == provider ? "stop.circle.fill" : "play.circle.fill")
                            .font(.title2)
                            .foregroundStyle(previewing == provider ? AthenaTheme.danger : AthenaTheme.primary)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var modelSection: some View {
        Section {
            switch voices.state {
            case .missing:
                statusRow(icon: "arrow.down.circle", tint: AthenaTheme.primary,
                          title: "Model indirilmedi",
                          detail: "Yaklaşık 140 MB. Wi-Fi önerilir.")
                Button {
                    voices.download()
                } label: {
                    Label("Modeli indir", systemImage: "arrow.down.circle.fill")
                }
            case .downloading(let progress):
                VStack(alignment: .leading, spacing: 8) {
                    HStack {
                        Text("İndiriliyor")
                        Spacer()
                        Text("\(Int(progress * 100))%")
                            .monospacedDigit()
                            .foregroundStyle(AthenaTheme.muted)
                    }
                    ProgressView(value: progress)
                        .tint(AthenaTheme.primary)
                }
                Button("İndirmeyi iptal et", role: .destructive) {
                    voices.cancelDownload()
                }
            case .verifying:
                HStack(spacing: 10) {
                    ProgressView()
                    Text("Dosyalar doğrulanıyor")
                        .foregroundStyle(AthenaTheme.muted)
                }
            case .ready:
                statusRow(icon: "checkmark.seal.fill", tint: AthenaTheme.ok,
                          title: "Model hazır",
                          detail: "\(voices.sizeLabel) · çevrimdışı kullanıma hazır")
                Button(role: .destructive) {
                    stopPreview()
                    voices.delete()
                } label: {
                    Label("Modeli sil", systemImage: "trash")
                }
            case .failed(let message):
                statusRow(icon: "exclamationmark.triangle.fill", tint: AthenaTheme.danger,
                          title: "İndirme başarısız",
                          detail: message)
                Button {
                    voices.download()
                } label: {
                    Label("Tekrar dene", systemImage: "arrow.clockwise")
                }
            }

            DisclosureGroup(isExpanded: $showAdvanced) {
                VStack(alignment: .leading, spacing: 8) {
                    TextField("Model adresi", text: $urlDraft)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .font(AthenaTheme.mono)
                    Button("Kaydet") {
                        voices.setBaseURL(urlDraft)
                        urlDraft = voices.baseURLString
                    }
                    .disabled(urlDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
                .padding(.vertical, 4)
            } label: {
                Text("Gelişmiş")
                    .foregroundStyle(AthenaTheme.muted)
            }
        } header: {
            Text("Ses modeli")
        } footer: {
            Text("Model bir kez indirilir, uygulama içinde saklanır ve sonrasında internet olmadan çalışır. Dosyalar indirme sonrası SHA-256 ile doğrulanır.")
        }
    }

    private var infoSection: some View {
        Section("Bilgi") {
            LabeledContent("Motor", value: "Pocket TTS · sherpa-onnx")
            LabeledContent("Diller", value: "Türkçe")
            LabeledContent("Örnekleme", value: "24 kHz")
        }
    }

    private func statusRow(icon: String, tint: Color, title: String, detail: String) -> some View {
        HStack(spacing: 12) {
            Image(systemName: icon)
                .foregroundStyle(tint)
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                Text(detail)
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.muted)
            }
        }
    }

    private func select(_ provider: VoiceProvider) {
        voices.selected = provider
        if provider.needsModel && !voices.isReady {
            return
        }
    }

    private func togglePreview(_ provider: VoiceProvider) {
        if previewing == provider {
            stopPreview()
            return
        }
        stopPreview()
        previewing = provider
        if provider == .system {
            let utterance = AVSpeechUtterance(string: previewText)
            utterance.voice = AVSpeechSynthesisVoice(language: "tr-TR")
            utterance.rate = 0.5
            synthesizer.speak(utterance)
            let length = Double(previewText.count)
            Task { @MainActor in
                while previewing == provider && synthesizer.isSpeaking {
                    try? await Task.sleep(nanoseconds: 200_000_000)
                    if synthesizer.isSpeaking { _ = length }
                }
                if previewing == provider { previewing = nil }
            }
            return
        }
        guard let resource = provider.previewResource,
              let url = Bundle.main.url(forResource: resource, withExtension: "wav"),
              let wave = SherpaWave.read(url.path) else {
            previewing = nil
            return
        }
        let started = player.play(samples: wave.samples, sampleRate: wave.sampleRate) { _ in
        } onFinish: {
            Task { @MainActor in
                if previewing == provider { previewing = nil }
            }
        }
        if !started { previewing = nil }
    }

    private func stopPreview() {
        synthesizer.stopSpeaking(at: .immediate)
        player.stop()
        previewing = nil
    }
}
