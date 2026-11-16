import SwiftUI

struct TasksView: View {
    @EnvironmentObject private var api: AthenaAPI
    @EnvironmentObject private var calls: CallController

    @State private var tasks: [AthenaTask] = []
    @State private var message = ""
    @State private var delayMinutes = 5
    @State private var useExactTime = false
    @State private var exactDate = Date().addingTimeInterval(300)
    @State private var repeatMode = "once"
    @State private var busy = false
    @State private var notice = ""
    @State private var failure = ""

    var body: some View {
        ScrollView {
            VStack(spacing: 14) {
                createCard
                listCard
            }
            .padding(16)
        }
        .background(AthenaTheme.bg.ignoresSafeArea())
        .scrollDismissesKeyboard(.interactively)
        .navigationTitle("Görevler")
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(AthenaTheme.panel, for: .navigationBar)
        .toolbarBackground(.visible, for: .navigationBar)
        .task { await load() }
        .refreshable { await load() }
    }

    private var createCard: some View {
        AthenaCard {
            AthenaSectionTitle(icon: "bell.badge", title: "Yeni görev")
            Text("Athena belirlediğin saatte seni arar ve bu görevi sesli olarak yerine getirir. İstersen sohbet içinde de \"5 dakika sonra beni ara\" yazarak görev verebilirsin.")
                .font(.system(size: 12))
                .foregroundStyle(AthenaTheme.muted)
                .fixedSize(horizontal: false, vertical: true)
            AthenaField(label: "Görev", placeholder: "Örn. Durum bilgilendirmesi ver", text: $message)
            VStack(alignment: .leading, spacing: 6) {
                Text("NE ZAMAN")
                    .font(.system(size: 10.5, weight: .semibold))
                    .tracking(0.7)
                    .foregroundStyle(AthenaTheme.muted)
                HStack(spacing: 8) {
                    ForEach([5, 15, 60, 180], id: \.self) { minutes in
                        Button {
                            delayMinutes = minutes
                            useExactTime = false
                        } label: {
                            Text(minutes < 60 ? "\(minutes) dk" : "\(minutes / 60) saat")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(delayMinutes == minutes && !useExactTime ? AthenaTheme.bg : AthenaTheme.text)
                                .padding(.horizontal, 12)
                                .padding(.vertical, 8)
                                .background(delayMinutes == minutes && !useExactTime ? AthenaTheme.hud : AthenaTheme.control)
                                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
            VStack(alignment: .leading, spacing: 6) {
                Toggle(isOn: $useExactTime) {
                    Text("Belirli bir saat seç")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(AthenaTheme.text)
                }
                .tint(AthenaTheme.hud)
                if useExactTime {
                    DatePicker("Saat", selection: $exactDate, in: Date()...)
                        .datePickerStyle(.compact)
                        .tint(AthenaTheme.hud)
                        .font(.system(size: 13))
                        .foregroundStyle(AthenaTheme.text)
                }
            }
            Picker("Tekrar", selection: $repeatMode) {
                Text("Bir kez").tag("once")
                Text("Her gün").tag("daily")
                Text("Her hafta").tag("weekly")
            }
            .pickerStyle(.segmented)
            .tint(AthenaTheme.hud)
            AthenaButton(title: busy ? "Kaydediliyor..." : "Görevi kaydet", icon: "clock.badge", kind: .primary, disabled: busy || message.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, fullWidth: true) {
                Task { await create() }
            }
            if !notice.isEmpty {
                Text(notice)
                    .font(.system(size: 12))
                    .foregroundStyle(AthenaTheme.ok)
            }
            if !failure.isEmpty {
                Text(failure)
                    .font(.system(size: 12))
                    .foregroundStyle(AthenaTheme.danger)
            }
        }
    }

    private var listCard: some View {
        AthenaCard {
            AthenaSectionTitle(icon: "list.bullet", title: "Planlanan görevler")
            if tasks.isEmpty {
                Text("Henüz görev yok.")
                    .font(.system(size: 12))
                    .foregroundStyle(AthenaTheme.faint)
            }
            ForEach(tasks) { task in
                taskRow(task)
            }
        }
    }

    private func taskRow(_ task: AthenaTask) -> some View {
        HStack(spacing: 9) {
            Circle()
                .fill(stateColor(task))
                .frame(width: 7, height: 7)
            VStack(alignment: .leading, spacing: 2) {
                Text(task.message)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(AthenaTheme.text)
                    .lineLimit(2)
                Text("\(task.timeText) · \(stateLabel(task))")
                    .font(.system(size: 11))
                    .foregroundStyle(AthenaTheme.faint)
                    .lineLimit(1)
            }
            Spacer(minLength: 4)
            if task.isPending {
                Button {
                    Task { await cancel(task) }
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 12, weight: .bold))
                        .foregroundStyle(AthenaTheme.muted)
                        .frame(width: 28, height: 28)
                        .background(AthenaTheme.control)
                        .clipShape(Circle())
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(AthenaTheme.bg)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(AthenaTheme.borderSoft, lineWidth: 1))
    }

    private func stateColor(_ task: AthenaTask) -> Color {
        switch task.state {
        case "pending": return AthenaTheme.hud
        case "done": return AthenaTheme.ok
        case "failed": return AthenaTheme.danger
        default: return AthenaTheme.faint
        }
    }

    private func stateLabel(_ task: AthenaTask) -> String {
        switch task.state {
        case "pending": return "Bekliyor"
        case "done": return "Tamamlandı"
        case "failed": return "Başarısız"
        case "cancelled": return "İptal edildi"
        default: return task.state
        }
    }

    private func load() async {
        guard api.hasSession else { return }
        do {
            tasks = try await api.listTasks()
            for task in tasks {
                if task.isPending {
                    AthenaBackground.scheduleReminder(for: task)
                } else {
                    AthenaBackground.cancelReminder(taskID: task.id)
                }
            }
        } catch {
            failure = error.localizedDescription
        }
    }

    private func create() async {
        let clean = message.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        busy = true
        failure = ""
        notice = ""
        defer { busy = false }
        let target: Date
        if useExactTime {
            target = exactDate
        } else {
            target = Date().addingTimeInterval(TimeInterval(delayMinutes * 60))
        }
        do {
            let task = try await api.createTask(message: clean, at: target, model: api.chatModel, repeatMode: repeatMode)
            tasks.append(task)
            tasks.sort { $0.at < $1.at }
            AthenaBackground.scheduleReminder(for: task)
            message = ""
            notice = "Görev kaydedildi. Athena \(task.timeText) saatinde seni arayacak."
        } catch {
            failure = error.localizedDescription
        }
    }

    private func cancel(_ task: AthenaTask) async {
        do {
            try await api.cancelTask(id: task.id)
            AthenaBackground.cancelReminder(taskID: task.id)
            await load()
        } catch {
            failure = error.localizedDescription
        }
    }
}
