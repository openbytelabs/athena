import BackgroundTasks
import SwiftUI
import UserNotifications

@main
struct AthenaApp: App {
    @StateObject private var api = AthenaAPI()
    @StateObject private var calls = CallController()
    @StateObject private var voices = VoiceModelStore.shared

    init() {
        AthenaBackground.register()
    }

    var body: some Scene {
        WindowGroup {
            AppShell()
                .environmentObject(api)
                .environmentObject(calls)
                .environmentObject(voices)
                .preferredColorScheme(.dark)
                .onOpenURL { url in
                    calls.handleDeepLink(url)
                }
        }
    }
}

struct AppShell: View {
    @EnvironmentObject private var api: AthenaAPI
    @EnvironmentObject private var calls: CallController
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        Group {
            if api.token.isEmpty {
                AuthView()
            } else {
                RootTabView()
            }
        }
        .onAppear {
            calls.configure(api: api)
            AthenaBackground.bind(api: api, calls: calls)
            AthenaBackground.requestAuthorization()
            AthenaBackground.schedule()
            #if DEBUG
            if ProcessInfo.processInfo.arguments.contains("-autostartcall") {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.7) {
                    calls.beginAthenaCall()
                }
            }
            if ProcessInfo.processInfo.arguments.contains("-verifycall") {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.7) {
                    calls.beginAthenaCall()
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 3.5) {
                    calls.handleDeepLink(URL(string: "athena://call")!)
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 6.0) {
                    calls.handleDeepLink(URL(string: "athena://end")!)
                }
            }
            #endif
        }
        .onChange(of: api.token) { _, token in
            if token.isEmpty {
                calls.stopPolling()
            } else {
                calls.configure(api: api)
                AthenaBackground.bind(api: api, calls: calls)
                AthenaBackground.schedule()
            }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active, !api.token.isEmpty {
                calls.configure(api: api)
            }
            if phase == .background {
                AthenaBackground.schedule()
            }
        }
    }
}

struct RootTabView: View {
    @EnvironmentObject private var calls: CallController

    var body: some View {
        TabView {
            HomeView()
                .tabItem {
                    Label("Sohbet", systemImage: "message")
                }
            NavigationStack {
                TasksView()
            }
            .tabItem {
                Label("Görevler", systemImage: "checklist")
            }
            SettingsView()
                .tabItem {
                    Label("Ayarlar", systemImage: "gearshape")
                }
        }
        .tint(AthenaTheme.primary)
        .overlay {
            AthenaEdgeRing(active: calls.phase == .listening || calls.phase == .speaking || calls.phase == .thinking)
        }
    }
}

enum AthenaBackground {
    static let taskID = "com.projectathena.Athena.refresh"

    private static weak var apiRef: AthenaAPI?
    private static weak var callsRef: CallController?
    private static let reminderDelegate = ReminderDelegate()

    static func register() {
        BGTaskScheduler.shared.register(forTaskWithIdentifier: taskID, using: nil) { task in
            handle(task)
        }
        UNUserNotificationCenter.current().delegate = reminderDelegate
    }

    static func bind(api: AthenaAPI, calls: CallController) {
        apiRef = api
        callsRef = calls
    }

    static func requestAuthorization() {
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge]) { _, _ in }
    }

    static func schedule() {
        let request = BGAppRefreshTaskRequest(identifier: taskID)
        request.earliestBeginDate = Date(timeIntervalSinceNow: 15 * 60)
        try? BGTaskScheduler.shared.submit(request)
    }

    private static func handle(_ task: BGTask) {
        schedule()
        guard let refresh = task as? BGAppRefreshTask else {
            task.setTaskCompleted(success: false)
            return
        }
        let work = Task { @MainActor in
            await poll()
            refresh.setTaskCompleted(success: true)
        }
        refresh.expirationHandler = {
            work.cancel()
        }
    }

    @MainActor
    private static func poll() async {
        guard let api = apiRef, let calls = callsRef, !api.token.isEmpty else { return }
        await api.refreshMe()
        guard !api.token.isEmpty else { return }
        guard let list = try? await api.listCalls() else { return }
        guard let userId = api.user?.id else { return }
        if let ringing = list.first(where: { $0.state == "ringing" && $0.isAthena && $0.toUserId == userId }) {
            if !calls.callActive {
                calls.beginIncoming(ringing)
            }
        }
        calls.reconcileMissedReminders(list, api: api)
    }

    static func scheduleReminder(for task: AthenaTask) {
        guard task.isPending else {
            cancelReminder(taskID: task.id)
            return
        }
        let seconds = TimeInterval(task.at) - Date().timeIntervalSince1970
        guard seconds > 0 else {
            cancelReminder(taskID: task.id)
            return
        }
        let content = UNMutableNotificationContent()
        content.title = "Athena hatırlatması"
        content.body = String(task.message.prefix(140))
        content.sound = .default
        content.userInfo = ["task_id": task.id, "message": task.message]
        let trigger = UNTimeIntervalNotificationTrigger(timeInterval: seconds, repeats: false)
        let request = UNNotificationRequest(identifier: "athena-task-\(task.id)", content: content, trigger: trigger)
        UNUserNotificationCenter.current().add(request)
    }

    static func cancelReminder(taskID: String) {
        let center = UNUserNotificationCenter.current()
        center.removePendingNotificationRequests(withIdentifiers: ["athena-task-\(taskID)"])
        center.removeDeliveredNotifications(withIdentifiers: ["athena-task-\(taskID)"])
    }

    static func notifyMissedReminder(taskID: String, message: String) {
        if !taskID.isEmpty {
            cancelReminder(taskID: taskID)
        }
        let content = UNMutableNotificationContent()
        content.title = "Athena aradı"
        content.body = message.isEmpty ? "Hatırlatma zamanı gelmişti ama aramaya yanıt verilmedi." : String(message.prefix(140))
        content.sound = .default
        content.userInfo = taskID.isEmpty ? [:] : ["task_id": taskID]
        let identifier = taskID.isEmpty ? "athena-missed-\(UUID().uuidString)" : "athena-task-\(taskID)"
        let request = UNNotificationRequest(identifier: identifier, content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request)
    }

    static func notifyIncomingCallFallback(callID: String, taskID: String, message: String) {
        let content = UNMutableNotificationContent()
        content.title = "Athena seni arıyor"
        content.body = message.isEmpty ? "Yanıtlamak için dokun." : String(message.prefix(140))
        content.sound = .default
        content.interruptionLevel = .timeSensitive
        var info: [String: Any] = ["call_id": callID]
        if !taskID.isEmpty {
            info["task_id"] = taskID
        }
        content.userInfo = info
        let request = UNNotificationRequest(identifier: "athena-call-\(callID)", content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request)
    }

    private final class ReminderDelegate: NSObject, UNUserNotificationCenterDelegate {
        func userNotificationCenter(_ center: UNUserNotificationCenter,
                                    willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
            if notification.request.content.userInfo["call_id"] != nil {
                return [.banner, .sound, .list]
            }
            return [.banner, .sound]
        }

        func userNotificationCenter(_ center: UNUserNotificationCenter,
                                    didReceive response: UNNotificationResponse) async {
            let info = response.notification.request.content.userInfo
            if let callID = info["call_id"] as? String, !callID.isEmpty {
                let target = URL(string: "athena://call/\(callID)")
                await MainActor.run {
                    callsRef?.handleDeepLink(target ?? URL(string: "athena://call")!)
                }
                return
            }
            guard info["task_id"] != nil else { return }
            let greeting = info["message"] as? String
            await MainActor.run {
                callsRef?.beginAthenaCall(greeting: greeting)
            }
        }
    }
}
