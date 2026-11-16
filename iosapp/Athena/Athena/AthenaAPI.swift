import Combine
import Foundation
import UIKit

struct AthenaUser: Codable, Identifiable, Equatable {
    let id: String
    var email: String
    var name: String?
    var status: String?
    var aiProviderId: String?
}

struct ChatMessage: Identifiable, Equatable, Codable {
    var id = UUID()
    var role: String
    var text: String
    var at = Date()

    var isUser: Bool { role == "user" }
}

struct CallInfo: Codable, Identifiable, Equatable {
    let callId: String
    var fromUserId: String
    var toUserId: String
    var state: String
    var transport: String?
    var metadata: [String: String]?
    var createdAt: Int64?
    var updatedAt: Int64?
    var acceptedAt: Int64?
    var endedAt: Int64?
    var endReason: String?

    var id: String { callId }

    var isAthena: Bool {
        metadata?["mode"] == "athena"
    }

    var displayName: String {
        if let name = metadata?["from_name"], !name.isEmpty { return name }
        return "Athena"
    }

    var source: String {
        metadata?["source"] ?? ""
    }

    var taskID: String {
        metadata?["task_id"] ?? ""
    }

    var isReminderCall: Bool {
        source == "schedule"
    }

    var message: String {
        metadata?["message"] ?? ""
    }
}

struct AIProviderInfo: Codable, Identifiable, Equatable {
    let id: String
    var label: String
    var type: String
    var baseUrl: String
    var model: String
    var status: String
    var hasKey: Bool
    var selected: Bool
    var lastTestAt: Int64?
    var lastTestOk: Bool?
    var lastError: String?
    var createdAt: Int64?
    var updatedAt: Int64?

    var isActive: Bool { status == "active" }
}

struct AIProvidersResponse: Decodable {
    let providers: [AIProviderInfo]
    let count: Int?
    let activeId: String?
}

struct AIProviderResponse: Decodable {
    let provider: AIProviderInfo
}

struct ProviderTestResponse: Decodable {
    let ok: Bool
    let error: String?
}

struct ActiveProviderResponse: Decodable {
    let activeId: String?
}

struct ProviderModelsResponse: Decodable {
    let models: [String]
    let current: String?
}

struct LocalAIProvider: Codable, Identifiable, Equatable {
    let id: String
    var label: String
    var type: String
    var baseURL: String
    var model: String
    var apiKey: String
}

struct AthenaTask: Codable, Identifiable, Equatable {
    let id: String
    var userId: String
    var kind: String
    var name: String
    var message: String
    var at: Int64
    var repeatMode: String
    var model: String?
    var state: String
    var lastError: String?
    var callId: String?
    var firedAt: Int64?
    var createdAt: Int64
    var updatedAt: Int64

    enum CodingKeys: String, CodingKey {
        case id
        case userId
        case kind
        case name
        case message
        case at
        case repeatMode = "repeat"
        case model
        case state
        case lastError
        case callId
        case firedAt
        case createdAt
        case updatedAt
    }

    var isPending: Bool { state == "pending" }
    var isDone: Bool { state == "done" }
    var isCancelled: Bool { state == "cancelled" }
    var isFailed: Bool { state == "failed" }

    var scheduledAt: Date {
        Date(timeIntervalSince1970: TimeInterval(at))
    }

    var timeText: String {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "tr-TR")
        formatter.dateFormat = "d MMM, HH:mm"
        return formatter.string(from: scheduledAt)
    }
}

struct TasksResponse: Decodable {
    let tasks: [AthenaTask]
    let count: Int?
}

struct TaskResponse: Decodable {
    let task: AthenaTask
}

struct ConnectionInfo: Codable, Identifiable, Equatable {
    let connectionId: String
    var nodeId: String
    var kind: String
    var transport: String
    var status: String
    var encrypted: Bool
    var createdAt: Int64?
    var updatedAt: Int64?
    var expiresAt: Int64?
    var messageCount: Int?

    var id: String { connectionId }
    var isActive: Bool { status == "active" || status == "open" }
}

struct ConnectionsResponse: Decodable {
    let connections: [ConnectionInfo]
    let count: Int?
}

struct NodeSummary: Codable, Equatable {
    let id: String?
    let type: String?
    let hostname: String?
    let address: String?
    let status: String?
    let load: Double?
    let services: [String]?
}

struct APIError: LocalizedError {
    let message: String
    let status: Int

    var errorDescription: String? { message }
}

private struct APIErrorBody: Decodable {
    let error: String?
}

private struct AuthResponse: Decodable {
    let accessToken: String
    let user: AthenaUser?
    let expiresAt: Int64?
}

private struct RefreshResponse: Decodable {
    let accessToken: String
    let expiresAt: Int64?
}

private struct MeResponse: Decodable {
    let user: AthenaUser
    let node: NodeSummary?
}

private struct ChatResponse: Decodable {
    let reply: String
    let taskId: String?
}

private struct AthenaCallResponse: Decodable {
    let call: CallInfo
}

struct CallsResponse: Decodable {
    let calls: [CallInfo]
    let next: Int64
}

struct CallsListResponse: Decodable {
    let calls: [CallInfo]
}

struct CallGetResponse: Decodable {
    let call: CallInfo
}

@MainActor
final class AthenaAPI: ObservableObject {
    static let defaultURL = "https://athenaproxy.yigitkabak.tr"

    @Published var url: String
    @Published var token: String
    @Published var user: AthenaUser?
    @Published var busy = false
    @Published var error = ""
    @Published var notice = ""
    @Published var messages: [ChatMessage] = []
    @Published var chatModel = ""
    @Published var providers: [AIProviderInfo] = []
    @Published private(set) var localProviders: [LocalAIProvider] = []
    @Published private(set) var localActiveID = ""

    private let defaults = UserDefaults.standard
    private var expiresAt: Int64 = 0
    private var refreshTask: Task<Bool, Never>?

    init() {
        let savedURL = (defaults.string(forKey: "athena-main-url") ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let initialURL: String
        if savedURL == "http://athenaproxy.yigitkabak.tr" || savedURL == "http://athenaproxy.yigitkabak.tr/" {
            initialURL = Self.defaultURL
            defaults.set(initialURL, forKey: "athena-main-url")
        } else {
            initialURL = savedURL.isEmpty ? Self.defaultURL : savedURL
        }
        url = initialURL
        token = defaults.string(forKey: "athena-main-token") ?? ""
        expiresAt = Int64(defaults.double(forKey: "athena-main-expires-at"))
        if let raw = defaults.data(forKey: "athena-main-user"),
           let saved = try? JSONDecoder().decode(AthenaUser.self, from: raw) {
            user = saved
        }
        chatModel = defaults.string(forKey: "athena-chat-model") ?? ""
        if let raw = defaults.data(forKey: "athena-local-providers"),
           let list = try? JSONDecoder().decode([LocalAIProvider].self, from: raw) {
            localProviders = list
        }
        localActiveID = defaults.string(forKey: "athena-local-active") ?? ""
    }

    var chatModelLabel: String {
        if chatModel.isEmpty { return "Otomatik" }
        if let provider = providers.first(where: { $0.id == chatModel }) {
            return provider.model.isEmpty ? provider.label : provider.model
        }
        return chatModel
    }

    func setChatModel(_ value: String) {
        chatModel = value
        defaults.set(value, forKey: "athena-chat-model")
    }

    func refreshProviders() async {
        if let response = try? await loadAIProviders() {
            providers = response.providers
        }
    }

    var hasSession: Bool {
        !token.isEmpty && user != nil
    }

    var configured: Bool {
        !baseURL.isEmpty
    }

    var baseURL: String {
        var value = url.trimmingCharacters(in: .whitespacesAndNewlines)
        while value.hasSuffix("/") { value.removeLast() }
        return value
    }

    func saveConfig(url: String) {
        var cleanURL = url.trimmingCharacters(in: .whitespacesAndNewlines)
        while cleanURL.hasSuffix("/") { cleanURL.removeLast() }
        self.url = cleanURL.isEmpty ? Self.defaultURL : cleanURL
        defaults.set(self.url, forKey: "athena-main-url")
        notice = "Sunucu ayarları kaydedildi."
        error = ""
    }

    func login(email: String, password: String) async -> Bool {
        busy = true
        error = ""
        notice = ""
        defer { busy = false }
        do {
            let data = try await perform(
                "/api/v1/auth/login",
                method: "POST",
                body: ["email": email.trimmingCharacters(in: .whitespacesAndNewlines), "password": password],
                auth: false
            )
            let response = try decode(AuthResponse.self, from: data)
            apply(token: response.accessToken, user: response.user, expiresAt: response.expiresAt)
            notice = "Giriş yapıldı."
            return true
        } catch {
            if let apiError = error as? APIError, apiError.status == 401 {
                self.error = "E-posta veya şifre hatalı."
            } else {
                self.error = error.localizedDescription
            }
            return false
        }
    }

    func register(email: String, password: String, name: String) async -> Bool {
        busy = true
        error = ""
        notice = ""
        defer { busy = false }
        do {
            let data = try await perform(
                "/api/v1/auth/register",
                method: "POST",
                body: [
                    "email": email.trimmingCharacters(in: .whitespacesAndNewlines),
                    "password": password,
                    "name": name.trimmingCharacters(in: .whitespacesAndNewlines),
                ],
                auth: false
            )
            let response = try decode(AuthResponse.self, from: data)
            apply(token: response.accessToken, user: response.user, expiresAt: response.expiresAt)
            notice = "Hesap oluşturuldu."
            return true
        } catch {
            if let apiError = error as? APIError, apiError.status == 409 {
                self.error = "Bu e-posta zaten kayıtlı."
            } else {
                self.error = error.localizedDescription
            }
            return false
        }
    }

    func refreshMe() async {
        guard !token.isEmpty else { return }
        if expiresAt > 0, expiresAt - Int64(Date().timeIntervalSince1970) < 3600 {
            _ = await ensureRefreshed()
        }
        do {
            let data = try await perform("/api/v1/auth/me", method: "GET", body: nil, auth: true)
            let response = try decode(MeResponse.self, from: data)
            user = response.user
            persistUser()
            error = ""
        } catch {
            if let apiError = error as? APIError, apiError.status == 401 {
                await expireSession()
            } else {
                self.error = error.localizedDescription
            }
        }
    }

    func probeConnection() async -> String {
        guard configured else {
            return "Sunucu adresi gerekli."
        }
        if token.isEmpty {
            return "Sunucuya ulaşılıyor olabilir ama oturum yok. Giriş yap."
        }
        do {
            let data = try await perform("/api/v1/auth/me", method: "GET", body: nil, auth: true)
            let response = try decode(MeResponse.self, from: data)
            user = response.user
            persistUser()
            error = ""
            let name = response.user.email
            let node = response.node?.hostname ?? ""
            return node.isEmpty ? "Bağlantı çalışıyor: \(name)" : "Bağlantı çalışıyor: \(name) · \(node)"
        } catch {
            if let apiError = error as? APIError {
                return apiError.message
            }
            return error.localizedDescription
        }
    }

    private func expireSession() async {
        token = ""
        user = nil
        messages = []
        expiresAt = 0
        refreshTask = nil
        defaults.removeObject(forKey: "athena-main-token")
        defaults.removeObject(forKey: "athena-main-user")
        defaults.removeObject(forKey: "athena-main-expires-at")
        notice = ""
        error = "Oturum süresi doldu. Yeniden giriş yap."
    }

    private func ensureRefreshed() async -> Bool {
        if let running = refreshTask {
            return await running.value
        }
        let task = Task { await self.refreshSession() }
        refreshTask = task
        let ok = await task.value
        refreshTask = nil
        return ok
    }

    private func refreshSession() async -> Bool {
        guard !token.isEmpty else { return false }
        guard let requestURL = URL(string: baseURL + "/api/v1/auth/refresh") else { return false }
        var request = URLRequest(url: requestURL)
        request.httpMethod = "POST"
        request.timeoutInterval = 25
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        do {
            let (data, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                return false
            }
            let next = try decode(RefreshResponse.self, from: data)
            apply(token: next.accessToken, user: user, expiresAt: next.expiresAt)
            return true
        } catch {
            return false
        }
    }

    func logout() async {
        if !token.isEmpty {
            _ = try? await perform("/api/v1/auth/logout", method: "POST", body: nil, auth: true)
        }
        token = ""
        user = nil
        messages = []
        expiresAt = 0
        refreshTask = nil
        notice = "Çıkış yapıldı."
        error = ""
        defaults.removeObject(forKey: "athena-main-token")
        defaults.removeObject(forKey: "athena-main-user")
        defaults.removeObject(forKey: "athena-main-expires-at")
    }

    func sendChat(_ message: String, model: String? = nil) async -> String? {
        let clean = message.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return nil }
        messages.append(ChatMessage(role: "user", text: clean))
        ChatHistoryStore.shared.append(role: "user", text: clean)
        busy = true
        error = ""
        defer { busy = false }
        var body: [String: Any] = ["message": clean, "session": "ios"]
        let chosen = (model ?? chatModel).trimmingCharacters(in: .whitespacesAndNewlines)
        if !chosen.isEmpty {
            body["model"] = chosen
        }
        if let provider = activeLocalProvider {
            do {
                let reply = sanitizeReply(try await directProviderChat(provider, clean))
                messages.append(ChatMessage(role: "athena", text: reply))
                ChatHistoryStore.shared.append(role: "athena", text: reply)
                return reply
            } catch {
                self.error = error.localizedDescription
                return nil
            }
        }
        do {
            let data = try await perform(
                "/api/v1/chat",
                method: "POST",
                body: body,
                auth: true
            )
            let response = try decode(ChatResponse.self, from: data)
            let reply = sanitizeReply(response.reply)
            messages.append(ChatMessage(role: "athena", text: reply))
            ChatHistoryStore.shared.append(role: "athena", text: reply)
            if let taskID = response.taskId, !taskID.isEmpty {
                await syncReminder(taskID: taskID)
            }
            return reply
        } catch {
            self.error = error.localizedDescription
            return nil
        }
    }

    func openHistorySession(_ session: ChatSession) {
        messages = session.messages
        ChatHistoryStore.shared.openSession(session.id)
    }

    func startNewChat() {
        messages = []
        ChatHistoryStore.shared.startNewChat()
    }

    private func syncReminder(taskID: String) async {
        guard let task = try? await getTask(id: taskID) else { return }
        AthenaBackground.scheduleReminder(for: task)
    }

    private func sanitizeReply(_ raw: String) -> String {
        var text = raw
        for tag in ["OPEN_URL", "OPENURL", "OPEN-URL"] {
            for target in markerTargets(tag, in: &text) {
                guard let url = URL(string: target), let scheme = url.scheme?.lowercased(), scheme == "http" || scheme == "https" else { continue }
                UIApplication.shared.open(url)
            }
        }
        for tag in ["MAIL", "DESCRIPTION"] {
            _ = markerTargets(tag, in: &text)
        }
        return text.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private func markerTargets(_ tag: String, in text: inout String) -> [String] {
        let prefix = "[[\(tag):"
        var out: [String] = []
        while let start = text.range(of: prefix) {
            guard let end = text.range(of: "]]", range: start.upperBound..<text.endIndex) else {
                text.removeSubrange(start.lowerBound..<text.endIndex)
                break
            }
            out.append(String(text[start.upperBound..<end.lowerBound]))
            text.removeSubrange(start.lowerBound..<end.upperBound)
        }
        return out
    }

    func athenaCall(message: String? = nil, source: String, deviceID: String) async throws -> CallInfo {
        var body: [String: Any] = ["source": source, "device_id": deviceID]
        if let message, !message.isEmpty {
            body["message"] = message
        }
        let data = try await perform("/api/v1/athena/call", method: "POST", body: body, auth: true)
        let response = try decode(AthenaCallResponse.self, from: data)
        return response.call
    }

    func acceptCall(id: String) async throws {
        _ = try await perform("/api/v1/calls/\(encodePath(id))/accept", method: "POST", body: nil, auth: true)
    }

    func rejectCall(id: String) async throws {
        _ = try await perform("/api/v1/calls/\(encodePath(id))/reject", method: "POST", body: nil, auth: true)
    }

    func endCall(id: String) async throws {
        _ = try await perform("/api/v1/calls/\(encodePath(id))/end", method: "POST", body: nil, auth: true)
    }

    func callEvents(since: Int64?) async throws -> CallsResponse {
        var path = "/api/v1/calls/events"
        if let since {
            path += "?since=\(since)&wait=25"
        }
        let data = try await perform(path, method: "GET", body: nil, auth: true)
        return try decode(CallsResponse.self, from: data)
    }

    func listCalls() async throws -> [CallInfo] {
        let data = try await perform("/api/v1/calls", method: "GET", body: nil, auth: true)
        return try decode(CallsListResponse.self, from: data).calls
    }

    func getCall(id: String) async throws -> CallInfo {
        let data = try await perform("/api/v1/calls/\(encodePath(id))", method: "GET", body: nil, auth: true)
        return try decode(CallGetResponse.self, from: data).call
    }

    func loadMe() async throws -> (AthenaUser, NodeSummary?) {
        let data = try await perform("/api/v1/auth/me", method: "GET", body: nil, auth: true)
        let response = try decode(MeResponse.self, from: data)
        return (response.user, response.node)
    }

    func loadAIProviders() async throws -> AIProvidersResponse {
        let infos = localProviders.map { localProviderInfo($0) }
        let active = localActiveID.isEmpty ? nil : localActiveID
        return AIProvidersResponse(providers: infos, count: infos.count, activeId: active)
    }

    func addAIProvider(label: String, type: String, baseURL: String, model: String, apiKey: String) async throws -> AIProviderInfo {
        let provider = LocalAIProvider(
            id: UUID().uuidString.lowercased(),
            label: label.isEmpty ? model : label,
            type: type,
            baseURL: baseURL,
            model: model,
            apiKey: apiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        )
        localProviders.append(provider)
        if localActiveID.isEmpty {
            localActiveID = provider.id
            setChatModel(provider.model)
        }
        persistLocalProviders()
        return localProviderInfo(provider)
    }

    func deleteAIProvider(id: String) async throws {
        localProviders.removeAll { $0.id == id }
        if localActiveID == id {
            localActiveID = ""
        }
        persistLocalProviders()
    }

    func testAIProvider(id: String) async throws -> ProviderTestResponse {
        guard let provider = localProviders.first(where: { $0.id == id }) else {
            throw APIError(message: "Kayıt bulunamadı.", status: 404)
        }
        do {
            _ = try await providerModelList(provider)
            return ProviderTestResponse(ok: true, error: nil)
        } catch {
            return ProviderTestResponse(ok: false, error: error.localizedDescription)
        }
    }

    func activateAIProvider(id: String) async throws {
        guard let provider = localProviders.first(where: { $0.id == id }) else {
            throw APIError(message: "Kayıt bulunamadı.", status: 404)
        }
        localActiveID = provider.id
        persistLocalProviders()
        setChatModel(provider.model)
    }

    func deactivateAIProvider(id: String) async throws {
        if localActiveID == id {
            localActiveID = ""
            persistLocalProviders()
        }
        if chatModel == id {
            setChatModel("")
        }
    }

    func loadConnections() async throws -> [ConnectionInfo] {
        let data = try await perform("/api/v1/connections", method: "GET", body: nil, auth: true)
        return try decode(ConnectionsResponse.self, from: data).connections
    }

    func listTasks() async throws -> [AthenaTask] {
        let data = try await perform("/api/v1/tasks", method: "GET", body: nil, auth: true)
        return try decode(TasksResponse.self, from: data).tasks
    }

    func getTask(id: String) async throws -> AthenaTask {
        let data = try await perform("/api/v1/tasks/\(encodePath(id))", method: "GET", body: nil, auth: true)
        return try decode(TaskResponse.self, from: data).task
    }

    func createTask(message: String, at: Date, model: String, repeatMode: String) async throws -> AthenaTask {
        var body: [String: Any] = [
            "message": message,
            "at": Int64(at.timeIntervalSince1970),
            "repeat": repeatMode,
        ]
        if !model.isEmpty {
            body["model"] = model
        }
        let data = try await perform("/api/v1/tasks", method: "POST", body: body, auth: true)
        return try decode(TaskResponse.self, from: data).task
    }

    func cancelTask(id: String) async throws {
        _ = try await perform("/api/v1/tasks/\(encodePath(id))", method: "DELETE", body: nil, auth: true)
    }

    func providerModels(id: String) async throws -> ProviderModelsResponse {
        guard let provider = localProviders.first(where: { $0.id == id }) else {
            throw APIError(message: "Kayıt bulunamadı.", status: 404)
        }
        let models = try await providerModelList(provider)
        return ProviderModelsResponse(models: models, current: provider.model)
    }

    func updateAIProviderModel(id: String, model: String) async throws -> AIProviderInfo {
        guard let provider = localProviders.first(where: { $0.id == id }) else {
            throw APIError(message: "Kayıt bulunamadı.", status: 404)
        }
        var updated = provider
        updated.model = model.trimmingCharacters(in: .whitespacesAndNewlines)
        if let index = localProviders.firstIndex(where: { $0.id == id }) {
            localProviders[index] = updated
        }
        persistLocalProviders()
        if localActiveID == id {
            setChatModel(updated.model)
        }
        return localProviderInfo(updated)
    }

    private var activeLocalProvider: LocalAIProvider? {
        localProviders.first { $0.id == localActiveID && !$0.apiKey.isEmpty }
    }

    private func persistLocalProviders() {
        if let data = try? JSONEncoder().encode(localProviders) {
            defaults.set(data, forKey: "athena-local-providers")
        }
        defaults.set(localActiveID, forKey: "athena-local-active")
    }

    private func localProviderInfo(_ provider: LocalAIProvider) -> AIProviderInfo {
        AIProviderInfo(
            id: provider.id,
            label: provider.label,
            type: provider.type,
            baseUrl: provider.baseURL,
            model: provider.model,
            status: "active",
            hasKey: !provider.apiKey.isEmpty,
            selected: provider.id == localActiveID,
            lastTestAt: nil,
            lastTestOk: nil,
            lastError: nil,
            createdAt: nil,
            updatedAt: nil
        )
    }

    private func providerCandidates(base: String, type: String) -> [String] {
        var value = base.trimmingCharacters(in: .whitespacesAndNewlines)
        while value.hasSuffix("/") { value.removeLast() }
        if value.isEmpty {
            value = type == "anthropic" ? "https://api.anthropic.com" : "https://api.openai.com/v1"
        }
        var out = [value]
        if type != "anthropic" {
            let rest = value
                .replacingOccurrences(of: "https://", with: "")
                .replacingOccurrences(of: "http://", with: "")
            if !rest.contains("/") {
                out.append(value + "/v1")
            }
        }
        return out
    }

    private func providerHeaders(_ provider: LocalAIProvider) -> [String: String] {
        if provider.type == "anthropic" {
            var headers = ["anthropic-version": "2023-06-01"]
            if !provider.apiKey.isEmpty {
                headers["x-api-key"] = provider.apiKey
            }
            return headers
        }
        return provider.apiKey.isEmpty ? [:] : ["Authorization": "Bearer \(provider.apiKey)"]
    }

    private func providerModelList(_ provider: LocalAIProvider) async throws -> [String] {
        var lastMessage = "Sağlayıcıya ulaşılamadı. Adresi ve bağlantıyı kontrol et."
        for base in providerCandidates(base: provider.baseURL, type: provider.type) {
            let path = provider.type == "anthropic" ? "/v1/models" : "/models"
            guard let url = URL(string: base + path) else {
                throw APIError(message: "Sağlayıcı adresi geçersiz.", status: 0)
            }
            var request = URLRequest(url: url)
            request.httpMethod = "GET"
            request.timeoutInterval = 30
            request.setValue("application/json", forHTTPHeaderField: "Accept")
            for (key, value) in providerHeaders(provider) {
                request.setValue(value, forHTTPHeaderField: key)
            }
            do {
                let (data, response) = try await URLSession.shared.data(for: request)
                guard let http = response as? HTTPURLResponse else {
                    throw APIError(message: "Sağlayıcı yanıtı okunamadı.", status: 0)
                }
                if http.statusCode == 404 {
                    lastMessage = "Adres bulunamadı: \(base)\(path)"
                    continue
                }
                guard (200..<300).contains(http.statusCode) else {
                    throw APIError(message: providerStatusMessage(http.statusCode, data), status: http.statusCode)
                }
                return try parseProviderModels(data)
            } catch let error as APIError {
                throw error
            } catch let error as URLError {
                if error.code == .timedOut {
                    throw APIError(message: "Sağlayıcı yanıt vermedi (zaman aşımı).", status: 0)
                }
                lastMessage = "Sağlayıcıya ulaşılamadı (kod \(error.code.rawValue)). Adresi ve bağlantıyı kontrol et."
            } catch {
                lastMessage = "Sağlayıcıya ulaşılamadı (beklenmeyen hata)."
            }
        }
        throw APIError(message: lastMessage, status: 0)
    }

    private func parseProviderModels(_ data: Data) throws -> [String] {
        guard let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw APIError(message: "Sağlayıcı yanıtı okunamadı.", status: 0)
        }
        if let list = object["data"] as? [[String: Any]] {
            let models = list.compactMap { $0["id"] as? String }
            return models
        }
        if let list = object["models"] as? [String] {
            return list
        }
        if object["object"] != nil {
            return []
        }
        throw APIError(message: "Sağlayıcı yanıtı beklenmeyen biçimde.", status: 0)
    }

    private func providerStatusMessage(_ status: Int, _ data: Data) -> String {
        let snippet = (String(data: data.prefix(2000), encoding: .utf8) ?? "")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if snippet.isEmpty {
            return "Sağlayıcı \(status) döndürdü."
        }
        return "Sağlayıcı \(status) döndürdü: \(snippet)"
    }

    private func directProviderChat(_ provider: LocalAIProvider, _ message: String) async throws -> String {
        let clean = message.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !provider.model.isEmpty else {
            throw APIError(message: "Model adı gerekli.", status: 0)
        }
        let system = "Sen Athena'sın. Kullanıcıyla Türkçe, kısa ve doğal konuş. Markdown, liste veya kod bloğu kullanma."
        var lastMessage = "Sağlayıcıya ulaşılamadı. Adresi ve bağlantıyı kontrol et."
        for base in providerCandidates(base: provider.baseURL, type: provider.type) {
            let endpoint = provider.type == "anthropic" ? base + "/v1/messages" : base + "/chat/completions"
            guard let url = URL(string: endpoint) else {
                throw APIError(message: "Sağlayıcı adresi geçersiz.", status: 0)
            }
            var payload: [String: Any]
            if provider.type == "anthropic" {
                payload = [
                    "model": provider.model,
                    "max_tokens": 1024,
                    "system": system,
                    "messages": [["role": "user", "content": clean]],
                ]
            } else {
                payload = [
                    "model": provider.model,
                    "temperature": 0.4,
                    "messages": [
                        ["role": "system", "content": system],
                        ["role": "user", "content": clean],
                    ],
                ]
            }
            var request = URLRequest(url: url)
            request.httpMethod = "POST"
            request.timeoutInterval = 90
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.setValue("application/json", forHTTPHeaderField: "Accept")
            for (key, value) in providerHeaders(provider) {
                request.setValue(value, forHTTPHeaderField: key)
            }
            request.httpBody = try JSONSerialization.data(withJSONObject: payload)
            do {
                let (data, response) = try await URLSession.shared.data(for: request)
                guard let http = response as? HTTPURLResponse else {
                    throw APIError(message: "Sağlayıcı yanıtı okunamadı.", status: 0)
                }
                if http.statusCode == 404 {
                    lastMessage = "Adres bulunamadı: \(endpoint)"
                    continue
                }
                guard (200..<300).contains(http.statusCode) else {
                    throw APIError(message: providerStatusMessage(http.statusCode, data), status: http.statusCode)
                }
                guard let reply = parseProviderReply(data, type: provider.type) else {
                    throw APIError(message: "Sağlayıcı boş yanıt döndürdü.", status: 0)
                }
                return reply
            } catch let error as APIError {
                throw error
            } catch let error as URLError {
                if error.code == .timedOut {
                    throw APIError(message: "Sağlayıcı yanıt vermedi (zaman aşımı).", status: 0)
                }
                lastMessage = "Sağlayıcıya ulaşılamadı (kod \(error.code.rawValue))."
            } catch {
                lastMessage = "Sağlayıcıya ulaşılamadı (beklenmeyen hata)."
            }
        }
        throw APIError(message: lastMessage, status: 0)
    }

    private func parseProviderReply(_ data: Data, type: String) -> String? {
        guard let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return nil
        }
        if type == "anthropic" {
            if let content = object["content"] as? [[String: Any]] {
                for block in content where (block["type"] as? String) == "text" {
                    if let text = block["text"] as? String, !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        return text
                    }
                }
            }
            return nil
        }
        guard let choices = object["choices"] as? [[String: Any]], let first = choices.first else {
            return nil
        }
        if let message = first["message"] as? [String: Any], let content = message["content"] as? String {
            return content
        }
        if let text = first["text"] as? String {
            return text
        }
        return nil
    }

    private func apply(token: String, user: AthenaUser?, expiresAt: Int64? = nil) {
        self.token = token
        self.user = user
        if let expiresAt, expiresAt > 0 {
            self.expiresAt = expiresAt
            defaults.set(Double(expiresAt), forKey: "athena-main-expires-at")
        }
        defaults.set(token, forKey: "athena-main-token")
        persistUser()
    }

    private func persistUser() {
        if let user, let raw = try? JSONEncoder().encode(user) {
            defaults.set(raw, forKey: "athena-main-user")
        } else {
            defaults.removeObject(forKey: "athena-main-user")
        }
    }

    private func encodePath(_ value: String) -> String {
        value.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? value
    }

    private func perform(_ path: String, method: String, body: [String: Any]?, auth: Bool, allowRefresh: Bool = true) async throws -> Data {
        guard configured || path.hasPrefix("/api/v1/auth/") else {
            throw APIError(message: "Sunucu adresi gerekli.", status: 0)
        }
        guard let requestURL = URL(string: baseURL + path) else {
            throw APIError(message: "Sunucu adresi geçersiz.", status: 0)
        }
        var request = URLRequest(url: requestURL)
        request.httpMethod = method
        request.timeoutInterval = 90
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let body {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try JSONSerialization.data(withJSONObject: body)
        }
        if auth && !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        do {
            let (data, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse else {
                throw APIError(message: "Sunucu yanıtı okunamadı.", status: 0)
            }
            if http.statusCode == 401, auth, allowRefresh, !path.hasPrefix("/api/v1/auth/") {
                if await ensureRefreshed() {
                    return try await perform(path, method: method, body: body, auth: auth, allowRefresh: false)
                }
            }
            guard (200..<300).contains(http.statusCode) else {
                let serverMessage = (try? JSONDecoder().decode(APIErrorBody.self, from: data))?.error
                throw APIError(message: friendly(serverMessage, status: http.statusCode), status: http.statusCode)
            }
            return data
        } catch let error as APIError {
            throw error
        } catch let error as URLError {
            switch error.code {
            case .timedOut:
                throw APIError(message: "Sunucu yanıtı gecikti. Bağlantıyı kontrol edip tekrar dene.", status: 0)
            case .notConnectedToInternet, .networkConnectionLost, .dataNotAllowed:
                throw APIError(message: "İnternet bağlantısı yok.", status: 0)
            case .cannotFindHost, .dnsLookupFailed:
                throw APIError(message: "Sunucu adresi bulunamadı. Ayarlardaki adresi kontrol et.", status: 0)
            case .cannotConnectToHost:
                throw APIError(message: "Sunucu bağlantıyı reddetti. Sunucu şu an kapalı olabilir.", status: 0)
            case .secureConnectionFailed, .serverCertificateHasBadDate, .serverCertificateNotYetValid, .serverCertificateUntrusted, .serverCertificateHasUnknownRoot, .clientCertificateRequired:
                throw APIError(message: "Güvenli bağlantı kurulamadı. Sunucu sertifikası geçersiz olabilir.", status: 0)
            case .httpTooManyRedirects, .unsupportedURL, .badURL:
                throw APIError(message: "Sunucu adresi geçersiz. Ayarlardaki adresi kontrol et.", status: 0)
            default:
                throw APIError(message: "Sunucuya ulaşılamadı (kod \(error.code.rawValue)). Adresi ve bağlantıyı kontrol et.", status: 0)
            }
        } catch {
            throw APIError(message: "Sunucuya ulaşılamadı (beklenmeyen hata). Adresi ve bağlantıyı kontrol et.", status: 0)
        }
    }

    private func friendly(_ serverMessage: String?, status: Int) -> String {
        switch status {
        case 401:
            if let serverMessage, serverMessage.contains("user") {
                return "Oturum geçersiz veya süresi doldu. Yeniden giriş yap."
            }
            return serverMessage ?? "Giriş gerekli veya oturum süresi doldu."
        case 403: return serverMessage ?? "Bu işlem için yetki yok."
        case 404: return serverMessage ?? "Kayıt bulunamadı."
        case 409:
            if let serverMessage, serverMessage.contains("kayıtlı") {
                return serverMessage
            }
            return serverMessage ?? "Bu e-posta zaten kayıtlı."
        case 429: return "Çok fazla istek gönderildi. Biraz bekle."
        case 502, 503:
            if let serverMessage, !serverMessage.isEmpty {
                return serverMessage
            }
            return "Sunucu şu anda yanıt veremiyor. Biraz sonra tekrar dene."
        case 504: return "Sunucu yanıtı zaman aşımına uğradı. Tekrar dene."
        default: return serverMessage ?? "İstek tamamlanamadı."
        }
    }

    private func decode<T: Decodable>(_ type: T.Type, from data: Data) throws -> T {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        do {
            return try decoder.decode(type, from: data)
        } catch {
            throw APIError(message: "Sunucu yanıtı okunamadı.", status: 0)
        }
    }
}
