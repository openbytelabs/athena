import Combine
import Foundation

struct ChatFolder: Identifiable, Equatable, Codable {
    var id = UUID()
    var name: String
    var createdAt = Date()
}

struct ChatSession: Identifiable, Equatable, Codable {
    var id = UUID()
    var folderID: UUID?
    var title: String
    var messages: [ChatMessage]
    var createdAt = Date()
    var updatedAt = Date()
}

@MainActor
final class ChatHistoryStore: ObservableObject {
    static let shared = ChatHistoryStore()

    @Published private(set) var folders: [ChatFolder] = []
    @Published private(set) var sessions: [ChatSession] = []
    @Published private(set) var currentSessionID: UUID?

    private struct HistoryState: Codable {
        var folders: [ChatFolder]
        var sessions: [ChatSession]
    }

    private var fileURL: URL {
        let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
        return docs.appendingPathComponent("athena-chats.json")
    }

    private init() {
        load()
    }

    func load() {
        guard let data = try? Data(contentsOf: fileURL),
              let state = try? JSONDecoder().decode(HistoryState.self, from: data) else { return }
        folders = state.folders
        sessions = state.sessions.sorted { $0.updatedAt > $1.updatedAt }
    }

    private func persist() {
        guard let data = try? JSONEncoder().encode(HistoryState(folders: folders, sessions: sessions)) else { return }
        try? data.write(to: fileURL, options: .atomic)
    }

    func append(role: String, text: String) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let message = ChatMessage(role: role, text: trimmed)
        if let id = currentSessionID, let index = sessions.firstIndex(where: { $0.id == id }) {
            sessions[index].messages.append(message)
            sessions[index].updatedAt = Date()
            if role == "user" && sessions[index].title.isEmpty {
                sessions[index].title = String(trimmed.prefix(48))
            }
        } else {
            let session = ChatSession(
                folderID: nil,
                title: role == "user" ? String(trimmed.prefix(48)) : "",
                messages: [message]
            )
            currentSessionID = session.id
            sessions.insert(session, at: 0)
        }
        persist()
    }

    func openSession(_ id: UUID) {
        currentSessionID = id
        if let index = sessions.firstIndex(where: { $0.id == id }) {
            if sessions[index].title.isEmpty {
                sessions[index].title = sessions[index].messages.first(where: { $0.isUser }).map {
                    String($0.text.prefix(48))
                } ?? "Sohbet"
            }
        }
        persist()
    }

    func startNewChat() {
        currentSessionID = nil
    }

    var currentSessionTitle: String {
        sessions.first(where: { $0.id == currentSessionID })?.title ?? ""
    }

    func createFolder(named name: String) {
        let clean = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        folders.append(ChatFolder(name: clean))
        persist()
    }

    func renameFolder(_ id: UUID, to name: String) {
        let clean = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, let index = folders.firstIndex(where: { $0.id == id }) else { return }
        folders[index].name = clean
        persist()
    }

    func deleteFolder(_ id: UUID) {
        folders.removeAll { $0.id == id }
        for index in sessions.indices where sessions[index].folderID == id {
            sessions[index].folderID = nil
        }
        persist()
    }

    func moveSession(_ sessionID: UUID, to folderID: UUID?) {
        guard let index = sessions.firstIndex(where: { $0.id == sessionID }) else { return }
        sessions[index].folderID = folderID
        persist()
    }

    func renameSession(_ sessionID: UUID, to title: String) {
        let clean = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let index = sessions.firstIndex(where: { $0.id == sessionID }) else { return }
        sessions[index].title = clean.isEmpty ? "Sohbet" : clean
        persist()
    }

    func deleteSession(_ sessionID: UUID) {
        sessions.removeAll { $0.id == sessionID }
        if currentSessionID == sessionID {
            currentSessionID = nil
        }
        persist()
    }
}
