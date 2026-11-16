import SwiftUI

struct ChatHistoryView: View {
    @EnvironmentObject private var api: AthenaAPI
    @ObservedObject private var history = ChatHistoryStore.shared
    @Environment(\.dismiss) private var dismiss

    @State private var showNewFolder = false
    @State private var newFolderName = ""
    @State private var renamingFolder: ChatFolder?
    @State private var folderRenameText = ""
    @State private var renamingSession: ChatSession?
    @State private var sessionRenameText = ""

    var body: some View {
        List {
            if !history.folders.isEmpty {
                Section("Klasörler") {
                    ForEach(history.folders) { folder in
                        Button {
                            navigateTarget = .folder(folder)
                        } label: {
                            HStack {
                                Image(systemName: "folder")
                                    .foregroundStyle(AthenaTheme.muted)
                                Text(folder.name)
                                    .foregroundStyle(AthenaTheme.text)
                                Spacer()
                                Text("\(history.sessions.filter { $0.folderID == folder.id }.count)")
                                    .font(.caption)
                                    .foregroundStyle(AthenaTheme.faint)
                                Image(systemName: "chevron.right")
                                    .font(.caption2)
                                    .foregroundStyle(AthenaTheme.faint)
                            }
                        }
                        .contextMenu {
                            Button {
                                renamingFolder = folder
                                folderRenameText = folder.name
                            } label: {
                                Label("Yeniden adlandır", systemImage: "pencil")
                            }
                            Button(role: .destructive) {
                                history.deleteFolder(folder.id)
                            } label: {
                                Label("Klasörü sil", systemImage: "trash")
                            }
                        }
                    }
                }
            }

            Section("Tüm sohbetler") {
                if unfiled.isEmpty {
                    Text("Henüz sohbet geçmişi yok.")
                        .foregroundStyle(AthenaTheme.faint)
                } else {
                    ForEach(unfiled) { session in
                        sessionRow(session)
                    }
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(AthenaTheme.groupedBg.ignoresSafeArea())
        .navigationTitle("Sohbet Geçmişi")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(AthenaTheme.panel, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .toolbar {
            ToolbarItem(placement: .topBarLeading) {
                Button {
                    api.startNewChat()
                    dismiss()
                } label: {
                    Image(systemName: "square.and.pencil")
                }
            }
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    showNewFolder = true
                    newFolderName = ""
                } label: {
                    Image(systemName: "folder.badge.plus")
                }
            }
        }
        .navigationDestination(isPresented: Binding(
            get: { navigateTarget != nil },
            set: { if !$0 { navigateTarget = nil } }
        )) {
            if let target = navigateTarget {
                switch target {
                case .folder(let folder):
                    FolderSessionsView(folder: folder)
                case .session(let session):
                    ChatSessionDetailView(sessionID: session.id)
                }
            }
        }
        .alert("Yeni klasör", isPresented: $showNewFolder) {
            TextField("Klasör adı", text: $newFolderName)
            Button("Oluştur") {
                history.createFolder(named: newFolderName)
            }
            Button("Vazgeç", role: .cancel) {}
        }
        .alert("Klasörü yeniden adlandır", isPresented: Binding(
            get: { renamingFolder != nil },
            set: { if !$0 { renamingFolder = nil } }
        )) {
            TextField("Klasör adı", text: $folderRenameText)
            Button("Kaydet") {
                if let folder = renamingFolder {
                    history.renameFolder(folder.id, to: folderRenameText)
                }
            }
            Button("Vazgeç", role: .cancel) {}
        }
        .alert("Sohbeti yeniden adlandır", isPresented: Binding(
            get: { renamingSession != nil },
            set: { if !$0 { renamingSession = nil } }
        )) {
            TextField("Başlık", text: $sessionRenameText)
            Button("Kaydet") {
                if let session = renamingSession {
                    history.renameSession(session.id, to: sessionRenameText)
                }
            }
            Button("Vazgeç", role: .cancel) {}
        }
    }

    @State private var navigateTarget: SessionListTarget?

    private enum SessionListTarget {
        case folder(ChatFolder)
        case session(ChatSession)
    }

    private var unfiled: [ChatSession] {
        history.sessions.filter { $0.folderID == nil }
    }

    private func sessionRow(_ session: ChatSession) -> some View {
        Button {
            navigateTarget = .session(session)
        } label: {
            VStack(alignment: .leading, spacing: 4) {
                Text(session.title.isEmpty ? "Sohbet" : session.title)
                    .font(.body.weight(.medium))
                    .foregroundStyle(AthenaTheme.text)
                    .lineLimit(1)
                Text(dateLabel(session.updatedAt))
                    .font(.caption)
                    .foregroundStyle(AthenaTheme.faint)
            }
        }
        .contextMenu {
            if !history.folders.isEmpty {
                Menu {
                    ForEach(history.folders) { folder in
                        Button(folder.name) {
                            history.moveSession(session.id, to: folder.id)
                        }
                    }
                } label: {
                    Label("Klasöre taşı", systemImage: "folder")
                }
            }
            if session.folderID != nil {
                Button {
                    history.moveSession(session.id, to: nil)
                } label: {
                    Label("Klasörden çıkar", systemImage: "arrow.uturn.left")
                }
            }
            Button {
                renamingSession = session
                sessionRenameText = session.title
            } label: {
                Label("Yeniden adlandır", systemImage: "pencil")
            }
            Button(role: .destructive) {
                history.deleteSession(session.id)
            } label: {
                Label("Sil", systemImage: "trash")
            }
        }
    }

    private func dateLabel(_ date: Date) -> String {
        let formatter = RelativeDateTimeFormatter()
        formatter.unitsStyle = .abbreviated
        formatter.locale = Locale(identifier: "tr_TR")
        return formatter.localizedString(for: date, relativeTo: Date())
    }
}

struct FolderSessionsView: View {
    @EnvironmentObject private var api: AthenaAPI
    @ObservedObject private var history = ChatHistoryStore.shared
    let folder: ChatFolder

    var body: some View {
        List {
            if sessions.isEmpty {
                Text("Bu klasörde sohbet yok.")
                    .foregroundStyle(AthenaTheme.faint)
            } else {
                ForEach(sessions) { session in
                    NavigationLink {
                        ChatSessionDetailView(sessionID: session.id)
                    } label: {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(session.title.isEmpty ? "Sohbet" : session.title)
                                .font(.body.weight(.medium))
                                .foregroundStyle(AthenaTheme.text)
                                .lineLimit(1)
                            Text("\(session.messages.count) mesaj")
                                .font(.caption)
                                .foregroundStyle(AthenaTheme.faint)
                        }
                    }
                    .contextMenu {
                        Button {
                            history.moveSession(session.id, to: nil)
                        } label: {
                            Label("Klasörden çıkar", systemImage: "arrow.uturn.left")
                        }
                        Button(role: .destructive) {
                            history.deleteSession(session.id)
                        } label: {
                            Label("Sil", systemImage: "trash")
                        }
                    }
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(AthenaTheme.groupedBg.ignoresSafeArea())
        .navigationTitle(folder.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(AthenaTheme.panel, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
    }

    private var sessions: [ChatSession] {
        history.sessions.filter { $0.folderID == folder.id }
    }
}

struct ChatSessionDetailView: View {
    @EnvironmentObject private var api: AthenaAPI
    @ObservedObject private var history = ChatHistoryStore.shared
    let sessionID: UUID

    var body: some View {
        ScrollView {
            VStack(spacing: 8) {
                ForEach(session?.messages ?? []) { message in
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
            }
            .padding(16)
        }
        .background(AthenaTheme.bg.ignoresSafeArea())
        .navigationTitle(session?.title ?? "Sohbet")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(AthenaTheme.panel, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button("Devam et") {
                    if let session {
                        api.openHistorySession(session)
                    }
                }
                .disabled(session == nil)
            }
        }
    }

    private var session: ChatSession? {
        history.sessions.first(where: { $0.id == sessionID })
    }
}
