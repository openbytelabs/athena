import SwiftUI

struct HomeView: View {
    @EnvironmentObject private var api: AthenaAPI
    @EnvironmentObject private var calls: CallController
    @State private var draft = ""
    @State private var showHistory = false

    private static let bottomAnchor = "athena-chat-bottom"

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(spacing: 14) {
                            if api.messages.isEmpty && !calls.isConversing {
                                homeStage
                            } else {
                                orbStage
                                messages
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.top, 30)
                        .padding(.bottom, 14)
                    }
                    .scrollDismissesKeyboard(.interactively)
                    .onChange(of: api.messages.count) { _, _ in
                        scrollToBottom(proxy)
                    }
                    .onChange(of: api.messages.last?.text ?? "") { _, _ in
                        scrollToBottom(proxy)
                    }
                    .onChange(of: api.busy) { _, _ in
                        scrollToBottom(proxy)
                    }
                    .onChange(of: api.error) { _, _ in
                        scrollToBottom(proxy)
                    }
                }
                composer
            }
            .background(AthenaTheme.groupedBg.ignoresSafeArea())
            .overlay(alignment: .topLeading) {
                Text("Athena")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(AthenaTheme.faint)
                    .padding(.leading, 16)
                    .padding(.top, 8)
                    .allowsHitTesting(false)
            }
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button {
                        api.startNewChat()
                    } label: {
                        Image(systemName: "square.and.pencil")
                            .font(.subheadline.weight(.semibold))
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    HStack(spacing: 14) {
                        Button {
                            showHistory = true
                        } label: {
                            Image(systemName: "clock")
                                .font(.subheadline.weight(.semibold))
                        }
                        Button {
                            calls.beginAthenaCall()
                        } label: {
                            Image(systemName: calls.callActive ? "waveform" : "phone")
                                .font(.subheadline.weight(.semibold))
                        }
                    }
                }
            }
            .navigationDestination(isPresented: $showHistory) {
                ChatHistoryView()
            }
            .task {
                await api.refreshMe()
                await api.refreshProviders()
                calls.startPolling()
                #if DEBUG
                if ProcessInfo.processInfo.arguments.contains("-inline") {
                    calls.toggleInlineConversation()
                }
                #endif
            }
        }
    }

    private func scrollToBottom(_ proxy: ScrollViewProxy) {
        withAnimation(.easeOut(duration: 0.2)) {
            proxy.scrollTo(Self.bottomAnchor, anchor: .bottom)
        }
    }

    private var orbStage: some View {
        VStack(spacing: 8) {
            AthenaOrbView(
                phase: calls.phase,
                micLevel: calls.micLevel,
                outLevel: calls.outLevel
            ) {
                calls.toggleInlineConversation()
            }
            .frame(width: 264, height: 264)
            if calls.isConversing {
                HStack(spacing: 7) {
                    AthenaStatusDot(phase: calls.phase)
                    Text(calls.statusText)
                        .font(.footnote.weight(.medium))
                        .foregroundStyle(AthenaTheme.muted)
                }
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.top, 6)
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Athena orb")
    }

    private var homeStage: some View {
        GeometryReader { proxy in
            VStack(spacing: 20) {
                AthenaOrbView(
                    phase: calls.phase,
                    micLevel: calls.micLevel,
                    outLevel: calls.outLevel
                ) {
                    calls.toggleInlineConversation()
                }
                .frame(width: 296, height: 296)
                if calls.isConversing {
                    HStack(spacing: 7) {
                        AthenaStatusDot(phase: calls.phase)
                        Text(calls.statusText)
                            .font(.footnote.weight(.medium))
                            .foregroundStyle(AthenaTheme.muted)
                    }
                }
                VStack(alignment: .leading, spacing: 10) {
                    Text("Şunu sorabilirsin")
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(AthenaTheme.faint)
                        .textCase(.uppercase)
                        .kerning(0.6)
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 148), spacing: 8)], spacing: 8) {
                        ForEach(HomeView.suggestions, id: \.self) { suggestion in
                            Button {
                                guard !api.busy else { return }
                                Task { await api.sendChat(suggestion) }
                            } label: {
                                Text(suggestion)
                                    .font(.footnote.weight(.medium))
                                    .foregroundStyle(AthenaTheme.text)
                                    .multilineTextAlignment(.leading)
                                    .padding(.horizontal, 12)
                                    .padding(.vertical, 9)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background(AthenaTheme.panel)
                                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                            }
                            .buttonStyle(.plain)
                            .disabled(api.busy)
                        }
                    }
                }
                .padding(.top, 4)
            }
            .frame(width: proxy.size.width)
            .frame(minHeight: max(proxy.size.height, 320), alignment: .center)
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Athena orb")
    }

    static let suggestions: [String] = [
        "Bugün hava nasıl?",
        "Ekranda ne görüyorsun?",
        "Yarın saat 9 için hatırlatıcı kur",
        "Spotify'da bir şey çal",
        "Bana komik bir şey anlat",
        "Açıklarımda kaç tane sekme var?"
    ]

    private var messages: some View {
        VStack(spacing: 8) {
            ForEach(api.messages) { message in
                HStack(alignment: .bottom, spacing: 8) {
                    if message.isUser { Spacer(minLength: 36) }
                    Text(message.text)
                        .font(.body)
                        .foregroundStyle(message.isUser ? .white : AthenaTheme.text)
                        .multilineTextAlignment(.leading)
                        .padding(.horizontal, 13)
                        .padding(.vertical, 9)
                        .background(message.isUser ? AthenaTheme.bubbleUser : AthenaTheme.panel)
                        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                    if !message.isUser { Spacer(minLength: 36) }
                }
                .id(message.id)
            }
            if api.busy {
                HStack(spacing: 6) {
                    ProgressView().scaleEffect(0.7)
                    Text("Athena yanıtlıyor")
                        .font(.caption)
                        .foregroundStyle(AthenaTheme.faint)
                    Spacer()
                }
            }
            if !api.busy && !api.error.isEmpty {
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: "exclamationmark.circle")
                        .font(.caption)
                    Text(api.error)
                        .font(.caption)
                        .multilineTextAlignment(.leading)
                    Spacer(minLength: 0)
                }
                .foregroundStyle(AthenaTheme.danger)
                .padding(.horizontal, 4)
            }
            Color.clear
                .frame(height: 1)
                .id(Self.bottomAnchor)
        }
    }

    private var composer: some View {
        VStack(spacing: 0) {
            HStack(alignment: .bottom, spacing: 8) {
                ZStack(alignment: .topLeading) {
                    Text("Mesaj yaz")
                        .font(.body)
                        .foregroundStyle(AthenaTheme.faint)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 8)
                        .opacity(draft.isEmpty ? 1 : 0)
                    TextField("", text: $draft, axis: .vertical)
                        .lineLimit(1...5)
                        .font(.body)
                        .foregroundStyle(AthenaTheme.text)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 8)
                }
                Menu {
                    Button {
                        api.setChatModel("")
                    } label: {
                        Label("Otomatik", systemImage: api.chatModel.isEmpty ? "checkmark" : "circle")
                    }
                    if !api.providers.isEmpty {
                        Divider()
                        ForEach(api.providers) { provider in
                            Button {
                                api.setChatModel(provider.id)
                            } label: {
                                Label(provider.model.isEmpty ? provider.label : provider.model, systemImage: api.chatModel == provider.id ? "checkmark" : "circle")
                            }
                        }
                    }
                } label: {
                    Text(modelChipTitle)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(AthenaTheme.muted)
                        .lineLimit(1)
                        .frame(maxWidth: 104)
                }
                Button {
                    if calls.callActive {
                        calls.toggleMic()
                    } else {
                        calls.toggleInlineConversation()
                    }
                } label: {
                    Image(systemName: (calls.callActive ? calls.phase == .listening : calls.inlineActive) ? "stop.fill" : "mic.fill")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle((calls.callActive ? calls.phase == .listening : calls.inlineActive) ? AthenaTheme.danger : AthenaTheme.text)
                        .frame(width: 36, height: 36)
                }
                .buttonStyle(.plain)
                Button {
                    send()
                } label: {
                    Image(systemName: "arrow.up")
                        .font(.subheadline.weight(.bold))
                        .foregroundStyle(.white)
                        .frame(width: 36, height: 36)
                        .background(canSend ? AthenaTheme.primary : AthenaTheme.faint)
                        .clipShape(Circle())
                }
                .buttonStyle(.plain)
                .disabled(!canSend)
            }
            .padding(8)
            .background(AthenaTheme.panel)
            .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
            .padding(.horizontal, 12)
            .padding(.top, 6)
            .padding(.bottom, 8)
        }
        .background(AthenaTheme.groupedBg)
    }

    private var canSend: Bool {
        !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !api.busy
    }

    private var modelChipTitle: String {
        api.chatModel.isEmpty ? "Otomatik" : api.chatModelLabel
    }

    private func send() {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        draft = ""
        Task { await api.sendChat(text) }
    }
}

struct SettingsView: View {
    @EnvironmentObject private var api: AthenaAPI
    @EnvironmentObject private var calls: CallController
    @EnvironmentObject private var voices: VoiceModelStore

    @State private var serverURL = ""
    @State private var savedNotice = ""
    @State private var connectionNotice = ""
    @State private var providers: [AIProviderInfo] = []
    @State private var providerBusy = false
    @State private var providerNotice = ""
    @State private var providerError = ""
    @State private var modelChoices: [String] = []
    @State private var modelChoiceProvider: AIProviderInfo?

    var body: some View {
        NavigationStack {
            Form {
                accountSection
                providerSection
                featuresSection
                serverSection
                voiceSection
                aboutSection
            }
            .scrollContentBackground(.hidden)
            .background(AthenaTheme.groupedBg.ignoresSafeArea())
            .navigationTitle("Ayarlar")
            .onAppear {
                load()
                Task { await loadProviders() }
            }
            .confirmationDialog(
                modelChoiceProvider.map { "\($0.label) için model seç" } ?? "Model seç",
                isPresented: Binding(
                    get: { modelChoiceProvider != nil },
                    set: { if !$0 { modelChoiceProvider = nil } }
                ),
                titleVisibility: .visible
            ) {
                ForEach(modelChoices, id: \.self) { model in
                    Button(model) {
                        Task { await applyModel(model) }
                    }
                }
            }
        }
    }

    private var accountSection: some View {
        Section("Hesap") {
            if let user = api.user {
                LabeledContent("E-posta", value: user.email)
                if let name = user.name, !name.isEmpty {
                    LabeledContent("Ad", value: name)
                }
                LabeledContent("Durum", value: user.status ?? "active")
                Button("Bilgileri yenile") {
                    Task { await api.refreshMe() }
                }
                Button("Çıkış yap", role: .destructive) {
                    calls.stopPolling()
                    Task { await api.logout() }
                }
            } else {
                Text("Oturum bulunamadı.")
                    .foregroundStyle(AthenaTheme.muted)
            }
        }
    }

    private var providerSection: some View {
        Section {
            if providers.isEmpty {
                Text("Henüz hesap modeli yok.")
                    .foregroundStyle(AthenaTheme.muted)
            }
            ForEach(providers) { provider in
                HStack(spacing: 10) {
                    Circle()
                        .fill(provider.selected ? AthenaTheme.ok : (provider.isActive ? AthenaTheme.primary : AthenaTheme.faint))
                        .frame(width: 7, height: 7)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(provider.label)
                            .foregroundStyle(AthenaTheme.text)
                            .lineLimit(1)
                        Text("\(provider.type) · \(provider.model)")
                            .font(.caption)
                            .foregroundStyle(AthenaTheme.muted)
                            .lineLimit(1)
                    }
                    Spacer(minLength: 4)
                    Menu {
                        Button {
                            Task { await loadModels(provider) }
                        } label: {
                            Label("Modelleri listele", systemImage: "list.bullet")
                        }
                        Button {
                            Task { await testProvider(provider) }
                        } label: {
                            Label("Bağlantıyı test et", systemImage: "bolt.horizontal")
                        }
                        Button {
                            Task { await toggleProvider(provider) }
                        } label: {
                            Label(provider.selected ? "Devre dışı bırak" : "Kullan", systemImage: provider.selected ? "xmark" : "checkmark")
                        }
                        Button(role: .destructive) {
                            Task { await removeProvider(provider) }
                        } label: {
                            Label("Sil", systemImage: "trash")
                        }
                    } label: {
                        Image(systemName: "ellipsis.circle")
                            .font(.body)
                            .foregroundStyle(AthenaTheme.muted)
                    }
                }
            }
            NavigationLink {
                ProviderAddView(providers: $providers, notice: $providerNotice, failure: $providerError)
                    .environmentObject(api)
            } label: {
                Label("Model sağlayıcı ekle", systemImage: "plus.circle")
            }
            if providerBusy {
                HStack(spacing: 8) {
                    ProgressView().scaleEffect(0.7)
                    Text("İşleniyor")
                        .font(.caption)
                        .foregroundStyle(AthenaTheme.muted)
                }
            }
            if !providerNotice.isEmpty {
                Text(providerNotice)
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.ok)
            }
            if !providerError.isEmpty {
                Text(providerError)
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.danger)
            }
        } header: {
            Text("Model sağlayıcılar")
        } footer: {
            Text("Kendi API anahtarınla modelini bağla. API anahtarı yalnızca bu cihazda saklanır, ana sunucuya gönderilmez.")
        }
    }

    private var featuresSection: some View {
        Section("Özellikler") {
            NavigationLink {
                TasksView()
                    .environmentObject(api)
                    .environmentObject(calls)
            } label: {
                Label("Görevler", systemImage: "bell.badge")
            }
            NavigationLink {
                InterfacesView()
                    .environmentObject(api)
            } label: {
                Label("Arayüzler ve cihazlar", systemImage: "point.3.connected.trianglepath.dotted")
            }
        }
    }

    private var serverSection: some View {
        Section {
            TextField(AthenaAPI.defaultURL, text: $serverURL)
                .keyboardType(.URL)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
            Button("Kaydet") {
                api.saveConfig(url: serverURL)
                savedNotice = "Kaydedildi."
                connectionNotice = ""
                serverURL = api.url
            }
            Button("Bağlantıyı test et") {
                Task { connectionNotice = await api.probeConnection() }
            }
            if !savedNotice.isEmpty {
                Text(savedNotice)
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.ok)
            }
            if !connectionNotice.isEmpty {
                Text(connectionNotice)
                    .font(.caption)
                    .foregroundStyle(connectionNotice.contains("çalışıyor") ? AthenaTheme.ok : AthenaTheme.danger)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if !api.error.isEmpty {
                Text(api.error)
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.danger)
                    .fixedSize(horizontal: false, vertical: true)
            }
        } header: {
            Text("Ana sunucu")
        } footer: {
            Text("Hesap, görevler ve çağrılar bu sunucu üzerinden çalışır. Sohbet modeli sağlayıcıya doğrudan telefondan bağlanır.")
        }
    }

    private var voiceSection: some View {
        Section("Telefon araması") {
            NavigationLink {
                VoiceSettingsView()
                    .environmentObject(voices)
            } label: {
                Label("Konuşma sesi", systemImage: "waveform")
            }
            Button {
                calls.beginAthenaCall()
            } label: {
                Label("Beni ara", systemImage: "phone.fill")
            }
            Text("Athena yalnızca seni arar. Arama telefonun sistem çağrı ekranında başlar. Zamanlanmış aramalar uygulama kapalıyken de gelir.")
                .font(.caption)
                .foregroundStyle(AthenaTheme.muted)
        }
    }

    private var aboutSection: some View {
        Section("Hakkında") {
            LabeledContent("Proje", value: "Project Athena")
            LabeledContent("Sürüm", value: "1.0.0")
            HStack(spacing: 6) {
                Circle()
                    .fill(api.hasSession ? AthenaTheme.ok : AthenaTheme.danger)
                    .frame(width: 7, height: 7)
                Text(api.hasSession ? "Oturum açık" : "Oturum kapalı")
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.muted)
                Spacer()
                Text(api.url)
                    .font(AthenaTheme.mono)
                    .foregroundStyle(AthenaTheme.faint)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
        }
    }

    private func loadModels(_ provider: AIProviderInfo) async {
        providerBusy = true
        providerError = ""
        providerNotice = ""
        defer { providerBusy = false }
        do {
            let response = try await api.providerModels(id: provider.id)
            modelChoices = response.models
            modelChoiceProvider = provider
            if response.models.isEmpty {
                providerNotice = "Model listesi boş döndü."
            }
        } catch {
            providerError = error.localizedDescription
        }
    }

    private func applyModel(_ model: String) async {
        guard let provider = modelChoiceProvider else { return }
        providerBusy = true
        defer { providerBusy = false }
        do {
            _ = try await api.updateAIProviderModel(id: provider.id, model: model)
            await loadProviders()
            await api.refreshProviders()
            providerNotice = "\(provider.label) modeli \(model) olarak güncellendi."
        } catch {
            providerError = error.localizedDescription
        }
    }

    private func loadProviders() async {
        guard api.hasSession || !api.localProviders.isEmpty else { return }
        do {
            let response = try await api.loadAIProviders()
            providers = response.providers
            api.providers = response.providers
            providerError = ""
        } catch {
            providerError = error.localizedDescription
        }
    }

    private func testProvider(_ provider: AIProviderInfo) async {
        providerBusy = true
        providerError = ""
        providerNotice = ""
        defer { providerBusy = false }
        do {
            let result = try await api.testAIProvider(id: provider.id)
            await loadProviders()
            if result.ok {
                providerNotice = "Bağlantı çalışıyor."
            } else {
                providerError = result.error ?? "Bağlantı kurulamadı."
            }
        } catch {
            providerError = error.localizedDescription
        }
    }

    private func toggleProvider(_ provider: AIProviderInfo) async {
        providerBusy = true
        providerError = ""
        providerNotice = ""
        defer { providerBusy = false }
        do {
            if provider.selected {
                try await api.deactivateAIProvider(id: provider.id)
                providerNotice = "Hesap modeli devre dışı."
            } else {
                try await api.activateAIProvider(id: provider.id)
                providerNotice = "Hesap modeli kullanıma alındı."
            }
            await loadProviders()
        } catch {
            providerError = error.localizedDescription
        }
    }

    private func removeProvider(_ provider: AIProviderInfo) async {
        providerBusy = true
        providerError = ""
        providerNotice = ""
        defer { providerBusy = false }
        do {
            try await api.deleteAIProvider(id: provider.id)
            providerNotice = "Hesap modeli silindi."
            await loadProviders()
        } catch {
            providerError = error.localizedDescription
        }
    }

    private func load() {
        serverURL = api.url
    }
}

struct ProviderAddView: View {
    @EnvironmentObject private var api: AthenaAPI
    @Environment(\.dismiss) private var dismiss
    @Binding var providers: [AIProviderInfo]
    @Binding var notice: String
    @Binding var failure: String

    @State private var label = ""
    @State private var type = "openai"
    @State private var baseURL = ""
    @State private var model = ""
    @State private var apiKey = ""
    @State private var busy = false

    var body: some View {
        Form {
            Section {
                Picker("Tür", selection: $type) {
                    Text("OpenAI uyumlu").tag("openai")
                    Text("Anthropic").tag("anthropic")
                }
                TextField("Etiket", text: $label)
                TextField(type == "anthropic" ? "https://api.anthropic.com" : "https://api.openai.com/v1", text: $baseURL)
                    .keyboardType(.URL)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                SecureField("API anahtarı", text: $apiKey)
                TextField("Model adı", text: $model)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
            } header: {
                Text("Model")
            }
            Section {
                Button {
                    type = "openai"
                    label = "DeepSeek"
                    baseURL = "https://api.deepseek.com/v1"
                    model = "deepseek-chat"
                } label: {
                    Label("DeepSeek olarak doldur", systemImage: "bolt.horizontal")
                }
            }
            Section {
                Button {
                    Task { await add() }
                } label: {
                    HStack {
                        Text(busy ? "Ekleniyor..." : "Cihaza ekle")
                        Spacer()
                        if busy { ProgressView() }
                    }
                }
                .disabled(busy)
            }
        }
        .navigationTitle("Model sağlayıcı ekle")
        .navigationBarTitleDisplayMode(.inline)
    }

    private func add() async {
        let cleanModel = model.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanModel.isEmpty else {
            failure = "Model adı gerekli."
            return
        }
        busy = true
        defer { busy = false }
        do {
            _ = try await api.addAIProvider(
                label: label.trimmingCharacters(in: .whitespacesAndNewlines),
                type: type,
                baseURL: baseURL.trimmingCharacters(in: .whitespacesAndNewlines),
                model: cleanModel,
                apiKey: apiKey.trimmingCharacters(in: .whitespacesAndNewlines)
            )
            let response = try await api.loadAIProviders()
            providers = response.providers
            api.providers = response.providers
            notice = "Hesap modeli eklendi."
            failure = ""
            dismiss()
        } catch {
            failure = error.localizedDescription
        }
    }
}

struct InterfacesView: View {
    @EnvironmentObject private var api: AthenaAPI
    @State private var node: NodeSummary?
    @State private var connections: [ConnectionInfo] = []
    @State private var loading = false
    @State private var error = ""

    private var activeConnections: Int {
        connections.filter { $0.isActive }.count
    }

    var body: some View {
        List {
            Section("Hesap") {
                if let user = api.user {
                    LabeledContent("E-posta", value: user.email)
                    LabeledContent("Hesap", value: user.status ?? "active")
                    LabeledContent("Model", value: user.aiProviderId?.isEmpty == false ? "Hesap modeli seçili" : "Varsayılan")
                } else {
                    Text("Oturum bulunamadı.")
                        .foregroundStyle(AthenaTheme.muted)
                }
                if let node {
                    LabeledContent("Düğüm", value: node.hostname?.isEmpty == false ? node.hostname! : (node.id ?? "bağlı"))
                    LabeledContent("Adres", value: node.address?.isEmpty == false ? node.address! : "—")
                    LabeledContent("Durum", value: node.status ?? "—")
                } else {
                    LabeledContent("Düğüm", value: "bağlı değil")
                }
                LabeledContent("Aktif bağlantı", value: "\(activeConnections)")
            }
            Section("Bağlantılar") {
                if connections.isEmpty {
                    Text("Hesaba bağlı arayüz yok.")
                        .foregroundStyle(AthenaTheme.muted)
                }
                ForEach(connections) { connection in
                    HStack(spacing: 10) {
                        Circle()
                            .fill(connectionColor(connection))
                            .frame(width: 7, height: 7)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("\(connection.kind) · \(connection.transport)")
                                .font(.subheadline.weight(.medium))
                                .lineLimit(1)
                            Text("\(connection.nodeId) · \(connection.messageCount ?? 0) mesaj")
                                .font(.caption)
                                .foregroundStyle(AthenaTheme.faint)
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                        Spacer()
                        Text(connectionLabel(connection))
                            .font(.caption)
                            .foregroundStyle(connectionColor(connection))
                    }
                }
            }
            if !error.isEmpty {
                Section {
                    Text(error)
                        .font(.caption)
                        .foregroundStyle(AthenaTheme.danger)
                }
            }
            if loading {
                Section {
                    HStack {
                        Spacer()
                        ProgressView()
                        Spacer()
                    }
                }
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle("Arayüzler")
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
    }

    private func connectionColor(_ connection: ConnectionInfo) -> Color {
        switch connection.status {
        case "active", "open": return AthenaTheme.ok
        case "closed": return AthenaTheme.faint
        case "expired": return AthenaTheme.warn
        default: return AthenaTheme.muted
        }
    }

    private func connectionLabel(_ connection: ConnectionInfo) -> String {
        switch connection.status {
        case "active", "open": return "Aktif"
        case "closed": return "Kapalı"
        case "expired": return "Süresi doldu"
        default: return connection.status.isEmpty ? "Bilinmiyor" : connection.status
        }
    }

    private func load() async {
        guard api.hasSession else {
            error = "Arayüzleri görmek için giriş yap."
            return
        }
        loading = true
        error = ""
        defer { loading = false }
        do {
            async let me = api.loadMe()
            async let connectionList = api.loadConnections()
            let (user, nodeValue) = try await me
            api.user = user
            node = nodeValue
            connections = try await connectionList
        } catch {
            self.error = error.localizedDescription
        }
    }
}
