import AVFoundation
import CallKit
import Combine
import Speech
import SwiftUI
import UIKit

@MainActor
final class CallController: NSObject, ObservableObject {
    @Published var phase: AthenaPhase = .idle
    @Published var caption = ""
    @Published var transcript = ""
    @Published var callActive = false
    @Published var incoming: CallInfo?
    @Published var activeCall: CallInfo?
    @Published var error = ""
    @Published var isMuted = false
    @Published var recordingVoiceMessage = false
    @Published var inlineActive = false
    @Published var micLevel: Double = 0
    @Published var outLevel: Double = 0

    private var api: AthenaAPI?
    private var speechToken = UUID()
    private let synthesizer = AVSpeechSynthesizer()
    private let pocketPlayer = PocketVoicePlayer()
    private let voiceStore = VoiceModelStore.shared
    private let synthDelegate = SpeechSynthDelegate()
    private let audioEngine = AVAudioEngine()
    private var recognitionRequest: SFSpeechAudioBufferRecognitionRequest?
    private var recognitionTask: SFSpeechRecognitionTask?
    private var recognizer: SFSpeechRecognizer?
    private var silenceTask: Task<Void, Never>?
    private var maxTask: Task<Void, Never>?
    private var speechTask: Task<Void, Never>?
    private var meterTask: Task<Void, Never>?
    private var pollTask: Task<Void, Never>?
    private let audioQueue = DispatchQueue(label: "com.projectathena.audio", qos: .userInitiated)
    private var speechAuthorized = false
    private var micAuthorized = false
    private var tapInstalled = false
    private var emptyTurns = 0
    private var inlineEmptyTurns = 0
    private var endAfterSpeech = false
    private var voiceMessageText = ""
    private var deliveredCallID = ""
    private var pocketSpeaking = false

    private let provider: CXProvider
    private let callController = CXCallController()
    private let greetingPlayer = AthenaGreetingPlayer()
    private var callUUID: UUID?
    private var pendingIncoming: [UUID: CallInfo] = [:]
    private let deviceID: String

    override init() {
        let defaults = UserDefaults.standard
        if let saved = defaults.string(forKey: "athena-device-id"), !saved.isEmpty {
            deviceID = saved
        } else {
            let next = UUID().uuidString
            defaults.set(next, forKey: "athena-device-id")
            deviceID = next
        }
        let configuration = CXProviderConfiguration()
        configuration.supportsVideo = false
        configuration.maximumCallGroups = 1
        configuration.maximumCallsPerCallGroup = 1
        configuration.supportedHandleTypes = [.generic]
        configuration.includesCallsInRecents = true
        configuration.ringtoneSound = "athena-ses.mp3"
        provider = CXProvider(configuration: configuration)
        super.init()
        provider.setDelegate(self, queue: nil)
        recognizer = SFSpeechRecognizer(locale: Locale(identifier: "tr-TR")) ?? SFSpeechRecognizer()
        recognizer?.delegate = self
        synthDelegate.onWillSpeak = { [weak self] progress in
            Task { @MainActor in
                self?.pulseSpeech(progress)
            }
        }
        synthDelegate.onFinish = { [weak self] in
            Task { @MainActor in
                self?.finishSpeechSynth()
            }
        }
        synthesizer.delegate = synthDelegate
    }

    func configure(api: AthenaAPI) {
        self.api = api
        if !api.token.isEmpty {
            startPolling()
        }
    }

    var statusText: String {
        if incoming != nil { return "Gelen arama" }
        switch phase {
        case .listening: return "Dinliyorum..."
        case .thinking: return "Düşünüyorum..."
        case .speaking: return "Konuşuyorum..."
        case .error: return error.isEmpty ? "Bir sorun oluştu" : error
        case .idle: return callActive ? "Bağlı" : "Athena hazır"
        }
    }

    private var outgoingStarted = false
    private var outgoingConnectPending = false

    func beginAthenaCall(greeting: String? = nil) {
        guard !callActive else { return }
        resetState()
        outgoingStarted = false
        outgoingConnectPending = false
        callActive = true
        phase = .thinking
        caption = "Athena aranıyor..."
        let uuid = UUID()
        callUUID = uuid
        pendingIncoming.removeValue(forKey: uuid)
        requestStartCall(uuid: uuid)
        Task {
            if let api, !api.token.isEmpty {
                if let call = try? await api.athenaCall(source: "ios", deviceID: deviceID) {
                    activeCall = call
                    try? await api.acceptCall(id: call.callId)
                }
            }
            outgoingConnectPending = true
            if outgoingStarted {
                outgoingConnectPending = false
                provider.reportOutgoingCall(with: uuid, connectedAt: Date())
            }
            await requestPermissions()
            try? await Task.sleep(nanoseconds: 650_000_000)
            guard callActive else { return }
            let clean = greeting?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            speak(clean.isEmpty ? "Merhaba, ben Athena. Seni dinliyorum." : clean)
        }
    }

    func beginIncoming(_ call: CallInfo) {
        guard !callActive else { return }
        if !call.taskID.isEmpty {
            AthenaBackground.cancelReminder(taskID: call.taskID)
        }
        resetState()
        incoming = call
        callActive = true
        phase = .thinking
        caption = call.message.isEmpty ? "Athena seni arıyor." : call.message
        reportIncomingCall(call)
    }

    func toggleMic() {
        guard callActive, incoming == nil else { return }
        switch phase {
        case .speaking:
            stopSpeaking()
            startListening()
        case .listening:
            finishListening()
        case .thinking:
            return
        default:
            startListening()
        }
    }

    func toggleMute() {
        isMuted.toggle()
    }

    func hangup() {
        stopAll(endServerCall: true, endCallKit: true)
    }

    func handleDeepLink(_ url: URL) {
        guard url.scheme == "athena" else { return }
        if url.host == "call" {
            let target = url.pathComponents.first(where: { $0 != "/" })
            if let target, !target.isEmpty, let api, !callActive {
                Task { @MainActor in
                    if let call = try? await api.getCall(id: target) {
                        if call.state == "ringing" {
                            beginIncoming(call)
                        } else if call.state == "accepted" {
                            activeCall = call
                            incoming = nil
                            callActive = true
                            phase = .thinking
                            caption = call.message.isEmpty ? "Bağlandı." : call.message
                            deliverCallMessage(call)
                        }
                    }
                }
                return
            }
            if !callActive {
                beginAthenaCall()
            }
            return
        }
        if url.host == "end" {
            hangup()
        }
    }

    func startPolling() {
        pollTask?.cancel()
        guard let api, !api.token.isEmpty else { return }
        pollTask = Task { [weak self] in
            guard let self else { return }
            if let calls = try? await api.listCalls() {
                for call in calls.sorted(by: { ($0.updatedAt ?? 0) > ($1.updatedAt ?? 0) }) {
                    self.applyCallEvent(call, api: api)
                }
            }
            var since: Int64?
            while !Task.isCancelled {
                do {
                    let response = try await api.callEvents(since: since)
                    since = response.next
                    for call in response.calls {
                        self.applyCallEvent(call, api: api)
                    }
                } catch {
                    if Task.isCancelled { break }
                    since = nil
                    if let fresh = try? await api.listCalls() {
                        for call in fresh.sorted(by: { ($0.updatedAt ?? 0) > ($1.updatedAt ?? 0) }) {
                            self.applyCallEvent(call, api: api)
                        }
                    }
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                }
            }
        }
    }

    func reconcileMissedReminders(_ list: [CallInfo], api: AthenaAPI) {
        for call in list where call.isReminderCall && call.state == "ended" && call.endReason == "timeout" {
            deliverMissedReminder(call, api: api)
        }
    }

    private func deliverMissedReminder(_ call: CallInfo, api: AthenaAPI) {
        guard let userId = api.user?.id, call.toUserId == userId else { return }
        guard !callActive, incoming == nil else { return }
        guard let createdAt = call.createdAt else { return }
        let now = Int64(Date().timeIntervalSince1970)
        guard now - createdAt <= 600 else { return }
        var delivered = Set(UserDefaults.standard.stringArray(forKey: "athena-reminder-call-ids") ?? [])
        guard !delivered.contains(call.callId) else { return }
        delivered.insert(call.callId)
        UserDefaults.standard.set(Array(delivered.suffix(64)), forKey: "athena-reminder-call-ids")
        AthenaBackground.notifyMissedReminder(taskID: call.taskID, message: call.message)
    }

    private func applyCallEvent(_ call: CallInfo, api: AthenaAPI) {
        guard let userId = api.user?.id, call.toUserId == userId, call.isAthena else { return }
        if call.state == "accepted" && !call.taskID.isEmpty {
            AthenaBackground.cancelReminder(taskID: call.taskID)
        }
        if call.state == "ringing" {
            if !callActive, call.source != "ios", incoming == nil {
                beginIncoming(call)
            }
            return
        }
        if call.isReminderCall, call.state == "ended", call.endReason == "timeout" {
            deliverMissedReminder(call, api: api)
        }
        if let active = activeCall, call.callId == active.callId {
            if call.state == "ended" || call.state == "rejected" {
                stopAll(endServerCall: false, endCallKit: true)
            }
            return
        }
        if let pending = incoming, call.callId == pending.callId, call.state == "accepted" {
            activeCall = call
            incoming = nil
            callActive = true
            phase = .thinking
            caption = call.message.isEmpty ? "Bağlandı." : call.message
            deliverCallMessage(call)
            return
        }
        if call.state == "ended" || call.state == "rejected" {
            if let pending = incoming, pending.callId == call.callId {
                stopAll(endServerCall: false, endCallKit: true)
            }
        }
    }

    func stopPolling() {
        pollTask?.cancel()
        pollTask = nil
    }

    var isConversing: Bool {
        callActive || inlineActive
    }

    func toggleInlineConversation() {
        guard !callActive else { return }
        if inlineActive {
            stopInlineConversation()
            return
        }
        inlineActive = true
        inlineEmptyTurns = 0
        beginVoiceMessage()
    }

    func stopInlineConversation() {
        inlineActive = false
        inlineEmptyTurns = 0
        stopAll(endServerCall: false, endCallKit: false)
    }

    func beginVoiceMessage() {
        guard !callActive else { return }
        if recordingVoiceMessage {
            finishVoiceMessage()
            return
        }
        Task {
            await requestPermissions()
            guard speechAuthorized && micAuthorized else {
                phase = .error
                caption = "Mikrofon ve konuşma tanıma izni gerekli."
                error = caption
                inlineActive = false
                return
            }
            startVoiceMessage()
        }
    }

    private var activeUUID: UUID? {
        if let callUUID { return callUUID }
        return pendingIncoming.first(where: { $0.value.callId == activeCall?.callId })?.key
    }

    private func requestStartCall(uuid: UUID) {
        let action = CXStartCallAction(call: uuid, handle: CXHandle(type: .generic, value: "Athena"))
        action.isVideo = false
        callController.request(CXTransaction(action: action)) { [weak self] error in
            guard error == nil, let self else { return }
            Task { @MainActor in
                guard self.callUUID == uuid else { return }
                self.outgoingStarted = true
                self.provider.reportOutgoingCall(with: uuid, startedConnectingAt: Date())
                if self.outgoingConnectPending {
                    self.outgoingConnectPending = false
                    self.provider.reportOutgoingCall(with: uuid, connectedAt: Date())
                }
            }
        }
    }

    private func reportIncomingCall(_ call: CallInfo) {
        let uuid = UUID()
        pendingIncoming[uuid] = call
        attemptIncomingReport(uuid: uuid, call: call, attempt: 1)
    }

    private func attemptIncomingReport(uuid: UUID, call: CallInfo, attempt: Int) {
        guard pendingIncoming[uuid]?.callId == call.callId, incoming?.callId == call.callId else {
            pendingIncoming.removeValue(forKey: uuid)
            return
        }
        let update = CXCallUpdate()
        update.remoteHandle = CXHandle(type: .generic, value: "Athena")
        update.localizedCallerName = call.displayName
        update.hasVideo = false
        update.supportsHolding = false
        update.supportsGrouping = false
        update.supportsUngrouping = false
        update.supportsDTMF = false
        provider.reportNewIncomingCall(with: uuid, update: update) { [weak self] error in
            Task { @MainActor in
                guard let self else { return }
                guard error == nil else {
                    self.pendingIncoming.removeValue(forKey: uuid)
                    if attempt < 4, self.incoming?.callId == call.callId {
                        try? await Task.sleep(nanoseconds: 1_400_000_000)
                        guard self.incoming?.callId == call.callId else { return }
                        self.pendingIncoming[uuid] = call
                        self.attemptIncomingReport(uuid: uuid, call: call, attempt: attempt + 1)
                    } else if self.incoming?.callId == call.callId {
                        self.fallbackIncoming(call)
                    }
                    return
                }
                self.pendingIncoming.removeValue(forKey: uuid)
            }
        }
    }

    private func fallbackIncoming(_ call: CallInfo) {
        guard incoming?.callId == call.callId else { return }
        incoming = nil
        callActive = false
        phase = .idle
        caption = ""
        transcript = ""
        AthenaBackground.notifyIncomingCallFallback(callID: call.callId, taskID: call.taskID, message: call.message)
    }

    private func acceptFromCallKit(uuid: UUID?) {
        let call = uuid.flatMap { pendingIncoming[$0] } ?? incoming
        guard let call else { return }
        if let uuid { pendingIncoming.removeValue(forKey: uuid) }
        callUUID = uuid
        incoming = nil
        activeCall = call
        callActive = true
        phase = .thinking
        caption = "Bağlanıyor..."
        Task {
            if let api, !api.token.isEmpty {
                try? await api.acceptCall(id: call.callId)
            }
            await requestPermissions()
            try? await Task.sleep(nanoseconds: 450_000_000)
            guard callActive else { return }
            deliverCallMessage(call)
        }
    }

    private func deliverCallMessage(_ call: CallInfo) {
        guard deliveredCallID != call.callId else { return }
        deliveredCallID = call.callId
        let message = call.message.isEmpty ? "Merhaba, ben Athena. Seni dinliyorum." : call.message
        speak(message, withGreeting: true)
    }

    private func resetState() {
        greetingPlayer.stop()
        incoming = nil
        activeCall = nil
        transcript = ""
        caption = ""
        error = ""
        emptyTurns = 0
        endAfterSpeech = false
        isMuted = false
        voiceMessageText = ""
        deliveredCallID = ""
    }

    private func speak(_ text: String, withGreeting: Bool = false) {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        stopListening()
        phase = .speaking
        caption = clean
        speechTask?.cancel()
        speechToken = UUID()
        let token = speechToken
        Task { [weak self] in
            guard let self else { return }
            await self.activateAudio()
            guard self.callActive, self.speechToken == token, !Task.isCancelled else { return }
            if withGreeting {
                await self.greetingPlayer.playGreeting()
                guard self.callActive, self.speechToken == token, !Task.isCancelled else { return }
            }
            self.speakSynth(clean)
        }
    }

    private func speakSynth(_ text: String) {
        let provider = voiceStore.effectiveProvider
        guard provider.needsModel else {
            speakSystemVoice(text)
            return
        }
        let token = speechToken
        let root = voiceStore.rootURL
        Task { [weak self] in
            guard let self else { return }
            do {
                let audio = try await PocketTTSEngine.shared.synthesize(text: text, provider: provider, root: root)
                guard self.speechToken == token, !Task.isCancelled else { return }
                self.synthesizer.stopSpeaking(at: .immediate)
                let started = self.pocketPlayer.play(samples: audio.samples, sampleRate: audio.sampleRate) { [weak self] level in
                    Task { @MainActor in self?.outLevel = level }
                } onFinish: { [weak self] in
                    Task { @MainActor in
                        guard let self, self.speechToken == token else { return }
                        self.pocketSpeaking = false
                        self.finishSpeechSynth()
                    }
                }
                guard started else { throw PocketTTSError.noAudio }
                self.pocketSpeaking = true
            } catch {
                guard self.speechToken == token, !Task.isCancelled else { return }
                self.pocketSpeaking = false
                self.speakSystemVoice(text)
            }
        }
    }

    private func speakSystemVoice(_ text: String) {
        pocketPlayer.stop()
        pocketSpeaking = false
        let utterance = AVSpeechUtterance(string: text)
        var voice = AVSpeechSynthesisVoice(language: "tr-TR")
        if voice == nil {
            voice = AVSpeechSynthesisVoice(language: Locale.current.language.languageCode?.identifier ?? "en-US")
        }
        utterance.voice = voice
        utterance.rate = 0.5
        utterance.pitchMultiplier = 1.0
        utterance.volume = isMuted ? 0 : 1
        utterance.postUtteranceDelay = 0.1
        synthesizer.stopSpeaking(at: .word)
        synthesizer.speak(utterance)
        startSpeechMeter()
        speechTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 2_500_000_000)
            guard let self, self.phase == .speaking, !self.synthesizer.isSpeaking else { return }
            self.finishSpeechSynth()
        }
    }

    private func pulseSpeech(_ progress: Double) {
        guard phase == .speaking else { return }
        let envelope = 0.45 + 0.55 * sin(progress * .pi)
        outLevel = min(1, max(0.14, envelope))
    }

    private func startSpeechMeter() {
        meterTask?.cancel()
        meterTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 90_000_000)
                guard let self, self.phase == .speaking else { break }
                guard self.synthesizer.isSpeaking else { break }
                self.outLevel = max(0.14, self.outLevel * 0.7)
            }
        }
    }

    private func finishSpeechSynth() {
        guard phase == .speaking else { return }
        speechTask = nil
        finishSpeaking()
    }

    private func finishSpeaking() {
        meterTask?.cancel()
        meterTask = nil
        outLevel = 0
        if !callActive {
            if inlineActive {
                beginVoiceMessage()
                return
            }
            phase = .idle
            caption = ""
            deactivateAudio()
            return
        }
        if endAfterSpeech {
            endAfterSpeech = false
            stopAll(endServerCall: true, endCallKit: true)
            return
        }
        startListening()
    }

    private func startListening() {
        guard callActive, !synthesizer.isSpeaking, !pocketPlayer.isPlaying else { return }
        guard speechAuthorized && micAuthorized else {
            Task {
                await requestPermissions()
                guard callActive, speechAuthorized, micAuthorized else {
                    phase = .error
                    caption = "Mikrofon ve konuşma tanıma izni gerekli."
                    error = caption
                    return
                }
                startListening()
            }
            return
        }
        guard let recognizer, recognizer.isAvailable else {
            phase = .error
            caption = "Konuşma tanıma şu anda kullanılamıyor."
            error = caption
            return
        }
        stopListening()
        transcript = ""
        phase = .listening
        caption = "Seni dinliyorum..."
        let request = SFSpeechAudioBufferRecognitionRequest()
        request.shouldReportPartialResults = true
        if recognizer.supportsOnDeviceRecognition {
            request.requiresOnDeviceRecognition = true
        }
        recognitionRequest = request
        Task { [weak self] in
            guard let self else { return }
            await self.activateAudio()
            guard self.callActive, self.phase == .listening, self.recognitionRequest === request else { return }
            let started = await self.startAudioEngine(request: request)
            guard self.callActive, self.phase == .listening else { return }
            guard started else {
                self.phase = .error
                self.caption = "Mikrofon başlatılamadı."
                self.error = self.caption
                return
            }
            self.tapInstalled = true
            self.recognitionTask = recognizer.recognitionTask(with: request) { [weak self] result, error in
                Task { @MainActor in
                    guard let self else { return }
                    if let result {
                        let text = result.bestTranscription.formattedString
                        self.transcript = text
                        self.resetSilenceTimer()
                        if result.isFinal {
                            self.finishListening()
                        }
                    }
                    if error != nil {
                        self.finishListening()
                    }
                }
            }
            self.maxTask = Task { [weak self] in
                try? await Task.sleep(nanoseconds: 18_000_000_000)
                guard !Task.isCancelled else { return }
                self?.finishListening()
            }
            self.resetSilenceTimer()
        }
    }

    private func startVoiceMessage() {
        guard let recognizer, recognizer.isAvailable else {
            phase = .error
            caption = "Konuşma tanıma şu anda kullanılamıyor."
            error = caption
            return
        }
        stopListening()
        recordingVoiceMessage = true
        voiceMessageText = ""
        transcript = ""
        phase = .listening
        caption = "Sesli mesaj kaydediliyor..."
        let request = SFSpeechAudioBufferRecognitionRequest()
        request.shouldReportPartialResults = true
        if recognizer.supportsOnDeviceRecognition {
            request.requiresOnDeviceRecognition = true
        }
        recognitionRequest = request
        Task { [weak self] in
            guard let self else { return }
            await self.activateAudio()
            guard self.recordingVoiceMessage, self.recognitionRequest === request else { return }
            let started = await self.startAudioEngine(request: request)
            guard self.recordingVoiceMessage else { return }
            guard started else {
                self.recordingVoiceMessage = false
                self.phase = .error
                self.caption = "Mikrofon başlatılamadı."
                self.error = self.caption
                return
            }
            self.tapInstalled = true
            self.recognitionTask = recognizer.recognitionTask(with: request) { [weak self] result, error in
                Task { @MainActor in
                    guard let self else { return }
                    if let result {
                        let text = result.bestTranscription.formattedString
                        self.voiceMessageText = text
                        self.transcript = text
                        self.resetVoiceSilenceTimer()
                        if result.isFinal { self.finishVoiceMessage() }
                    }
                    if error != nil { self.finishVoiceMessage() }
                }
            }
            self.maxTask = Task { [weak self] in
                try? await Task.sleep(nanoseconds: 30_000_000_000)
                guard !Task.isCancelled else { return }
                self?.finishVoiceMessage()
            }
            self.resetVoiceSilenceTimer()
        }
    }

    private func resetVoiceSilenceTimer() {
        silenceTask?.cancel()
        let hasText = !voiceMessageText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let delay: UInt64 = hasText ? 1_800_000_000 : 7_000_000_000
        silenceTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: delay)
            guard !Task.isCancelled else { return }
            self?.finishVoiceMessage()
        }
    }

    private func finishVoiceMessage() {
        guard recordingVoiceMessage else { return }
        let text = voiceMessageText.trimmingCharacters(in: .whitespacesAndNewlines)
        stopListening()
        recordingVoiceMessage = false
        voiceMessageText = ""
        guard !text.isEmpty else {
            if inlineActive {
                inlineEmptyTurns += 1
                if inlineEmptyTurns >= 2 {
                    inlineActive = false
                    phase = .idle
                    caption = "Sesli mesaj anlaşılamadı."
                    deactivateAudio()
                } else {
                    caption = "Seni duyamadım, tekrar söyler misin?"
                    startVoiceMessage()
                }
                return
            }
            phase = .idle
            caption = "Sesli mesaj anlaşılamadı."
            return
        }
        inlineEmptyTurns = 0
        phase = .thinking
        caption = "Athena yanıtlıyor..."
        Task {
            let reply = await api?.sendChat(text)
            guard !callActive else { return }
            if let reply, !reply.isEmpty {
                speakOutsideCall(reply)
            } else {
                inlineActive = false
                phase = .error
                caption = "Yanıt alınamadı."
                deactivateAudio()
            }
        }
    }

    private func speakOutsideCall(_ text: String) {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else {
            phase = .idle
            return
        }
        phase = .speaking
        caption = clean
        speechTask?.cancel()
        speechToken = UUID()
        let token = speechToken
        Task { [weak self] in
            guard let self else { return }
            await self.activateAudio()
            guard !self.callActive, self.speechToken == token, !Task.isCancelled else { return }
            self.speakSynth(clean)
        }
    }

    private func startAudioEngine(request: SFSpeechAudioBufferRecognitionRequest) async -> Bool {
        let engine = audioEngine
        return await withCheckedContinuation { (continuation: CheckedContinuation<Bool, Never>) in
            audioQueue.async {
                let input = engine.inputNode
                let format = input.outputFormat(forBus: 0)
                guard format.sampleRate > 0 else {
                    continuation.resume(returning: false)
                    return
                }
                var ticks = 0
                input.installTap(onBus: 0, bufferSize: 1024, format: format) { [weak self] buffer, _ in
                    request.append(buffer)
                    ticks += 1
                    guard ticks % 4 == 0, let level = Self.meterLevel(buffer) else { return }
                    DispatchQueue.main.async {
                        self?.micLevel = level
                    }
                }
                engine.prepare()
                do {
                    try engine.start()
                    continuation.resume(returning: true)
                } catch {
                    input.removeTap(onBus: 0)
                    continuation.resume(returning: false)
                }
            }
        }
    }

    nonisolated private static func meterLevel(_ buffer: AVAudioPCMBuffer) -> Double? {
        guard let data = buffer.floatChannelData?[0], buffer.frameLength > 0 else { return nil }
        let count = Int(buffer.frameLength)
        var sum: Float = 0
        for i in 0..<count {
            let v = data[i]
            sum += v * v
        }
        let rms = sqrt(sum / Float(count))
        return min(1, max(0, Double(rms) * 3.2))
    }

    private func resetSilenceTimer() {
        silenceTask?.cancel()
        let hasText = !transcript.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let delay: UInt64 = hasText ? 1_600_000_000 : 8_000_000_000
        silenceTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: delay)
            guard !Task.isCancelled else { return }
            self?.finishListening()
        }
    }

    private func finishListening() {
        guard phase == .listening, !recordingVoiceMessage else { return }
        let text = transcript.trimmingCharacters(in: .whitespacesAndNewlines)
        stopListening()
        guard callActive else { return }
        guard !text.isEmpty else {
            emptyTurns += 1
            if emptyTurns >= 2 {
                endAfterSpeech = true
                speak("Seni duyamadım. Görüşmek üzere.")
            } else {
                speak("Seni duyamadım. Tekrar söyler misin?")
            }
            return
        }
        emptyTurns = 0
        phase = .thinking
        caption = "Yanıt hazırlanıyor..."
        Task {
            let reply = await api?.sendChat(text)
            guard callActive else { return }
            if let reply, !reply.isEmpty {
                speak(reply)
            } else {
                speak("Şu anda yanıt veremiyorum. Biraz sonra tekrar dener misin?")
            }
        }
    }

    private func stopListening() {
        silenceTask?.cancel()
        silenceTask = nil
        maxTask?.cancel()
        maxTask = nil
        micLevel = 0
        if audioEngine.isRunning {
            audioEngine.stop()
        }
        if tapInstalled {
            audioEngine.inputNode.removeTap(onBus: 0)
            tapInstalled = false
        }
        recognitionRequest?.endAudio()
        recognitionTask?.cancel()
        recognitionRequest = nil
        recognitionTask = nil
    }

    private func stopSpeaking() {
        speechTask?.cancel()
        speechTask = nil
        speechToken = UUID()
        meterTask?.cancel()
        meterTask = nil
        outLevel = 0
        synthesizer.stopSpeaking(at: .immediate)
        pocketPlayer.stop()
        pocketSpeaking = false
    }

    private func stopAll(endServerCall: Bool, endCallKit: Bool) {
        greetingPlayer.stop()
        let call = activeCall
        let uuid = activeUUID
        if endCallKit, let uuid {
            let action = CXEndCallAction(call: uuid)
            callController.request(CXTransaction(action: action)) { _ in }
        }
        pendingIncoming.removeAll()
        endAfterSpeech = false
        stopSpeaking()
        stopListening()
        deactivateAudio()
        incoming = nil
        activeCall = nil
        callUUID = nil
        callActive = false
        recordingVoiceMessage = false
        phase = .idle
        caption = ""
        transcript = ""
        error = ""
        emptyTurns = 0
        inlineEmptyTurns = 0
        deliveredCallID = ""
        if endServerCall, let call, !call.callId.hasPrefix("local-"), let api {
            Task { try? await api.endCall(id: call.callId) }
        }
    }

    private func requestPermissions() async {
        if !speechAuthorized {
            let status = await withCheckedContinuation { (continuation: CheckedContinuation<SFSpeechRecognizerAuthorizationStatus, Never>) in
                SFSpeechRecognizer.requestAuthorization { continuation.resume(returning: $0) }
            }
            speechAuthorized = status == .authorized
        }
        if !micAuthorized {
            micAuthorized = await withCheckedContinuation { (continuation: CheckedContinuation<Bool, Never>) in
                AVAudioApplication.requestRecordPermission { continuation.resume(returning: $0) }
            }
        }
    }

    private func activateAudio() async {
        let session = AVAudioSession.sharedInstance()
        let failure = await withCheckedContinuation { (continuation: CheckedContinuation<String, Never>) in
            audioQueue.async {
                var message = ""
                do {
                    try session.setCategory(.playAndRecord, mode: .spokenAudio, options: [.duckOthers, .allowBluetoothHFP])
                    try session.overrideOutputAudioPort(.speaker)
                    try session.setActive(true)
                } catch {
                    message = error.localizedDescription
                }
                continuation.resume(returning: message)
            }
        }
        if !failure.isEmpty {
            error = "Ses aktarımı açılamadı: \(failure)"
            if caption.isEmpty { caption = error }
        }
    }

    private func deactivateAudio() {
        let session = AVAudioSession.sharedInstance()
        audioQueue.async {
            try? session.overrideOutputAudioPort(.none)
            try? session.setActive(false, options: [.notifyOthersOnDeactivation])
        }
    }
}

extension CallController: SFSpeechRecognizerDelegate {
    nonisolated func speechRecognizer(_ speechRecognizer: SFSpeechRecognizer, availabilityDidChange available: Bool) {
    }
}

extension CallController: CXProviderDelegate {
    nonisolated func providerDidReset(_ provider: CXProvider) {
        Task { @MainActor [weak self] in
            self?.stopAll(endServerCall: true, endCallKit: false)
        }
    }

    nonisolated func provider(_ provider: CXProvider, perform action: CXStartCallAction) {
        action.fulfill()
    }

    nonisolated func provider(_ provider: CXProvider, perform action: CXAnswerCallAction) {
        Task { @MainActor [weak self] in
            self?.acceptFromCallKit(uuid: action.callUUID)
            action.fulfill()
        }
    }

    nonisolated func provider(_ provider: CXProvider, perform action: CXEndCallAction) {
        Task { @MainActor [weak self] in
            guard let self else {
                action.fulfill()
                return
            }
            if let call = self.pendingIncoming[action.callUUID] {
                self.pendingIncoming.removeValue(forKey: action.callUUID)
                if self.incoming?.callId == call.callId {
                    self.stopAll(endServerCall: false, endCallKit: false)
                }
                if !call.callId.hasPrefix("local-"), let api = self.api {
                    try? await api.rejectCall(id: call.callId)
                }
            } else if action.callUUID == self.callUUID {
                self.stopAll(endServerCall: true, endCallKit: false)
            }
            action.fulfill()
        }
    }

    nonisolated func provider(_ provider: CXProvider, perform action: CXSetMutedCallAction) {
        Task { @MainActor [weak self] in
            self?.isMuted = action.isMuted
            action.fulfill()
        }
    }

    nonisolated func provider(_ provider: CXProvider, didActivate audioSession: AVAudioSession) {
        Task { @MainActor [weak self] in
            guard let self, self.callActive else { return }
            await self.activateAudio()
        }
    }

    nonisolated func provider(_ provider: CXProvider, didDeactivate audioSession: AVAudioSession) {
        Task { @MainActor [weak self] in
            self?.deactivateAudio()
        }
    }
}

final class AthenaGreetingPlayer: NSObject, AVAudioPlayerDelegate {
    private var player: AVAudioPlayer?
    private var greetingCompletion: ((Bool) -> Void)?

    private static let greetingOffset: TimeInterval = 8.0

    func stop() {
        player?.stop()
        player = nil
        let completion = greetingCompletion
        greetingCompletion = nil
        completion?(false)
    }

    func playGreeting() async -> Bool {
        await withCheckedContinuation { (continuation: CheckedContinuation<Bool, Never>) in
            guard let next = Self.makePlayer() else {
                continuation.resume(returning: false)
                return
            }
            stop()
            next.delegate = self
            next.currentTime = Self.greetingOffset
            greetingCompletion = { finished in
                continuation.resume(returning: finished)
            }
            next.play()
            player = next
        }
    }

    nonisolated func audioPlayerDidFinishPlaying(_ player: AVAudioPlayer, successfully flag: Bool) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            let completion = self.greetingCompletion
            self.greetingCompletion = nil
            completion?(flag)
        }
    }

    private static func makePlayer() -> AVAudioPlayer? {
        guard let url = Bundle.main.url(forResource: "athena-ses", withExtension: "mp3") else { return nil }
        return try? AVAudioPlayer(contentsOf: url)
    }
}

final class SpeechSynthDelegate: NSObject, AVSpeechSynthesizerDelegate {
    var onWillSpeak: ((Double) -> Void)?
    var onFinish: (() -> Void)?

    func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, willSpeakRangeOfSpeechString characterRange: NSRange, utterance: AVSpeechUtterance) {
        let length = Double(max(1, (utterance.speechString as NSString).length))
        let spoken = Double(characterRange.location + characterRange.length)
        onWillSpeak?(min(1, max(0, spoken / length)))
    }

    func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didFinish utterance: AVSpeechUtterance) {
        onFinish?()
    }

    func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didCancel utterance: AVSpeechUtterance) {
        onFinish?()
    }
}
