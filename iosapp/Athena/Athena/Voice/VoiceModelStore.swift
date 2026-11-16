import Combine
import CryptoKit
import Foundation

enum VoiceModelState: Equatable {
    case missing
    case downloading(Double)
    case verifying
    case ready
    case failed(String)

    var isBusy: Bool {
        switch self {
        case .downloading, .verifying: return true
        default: return false
        }
    }
}

struct VoiceManifest: Decodable {
    struct Entry: Decodable {
        let sha256: String
        let size: Int64
    }

    let name: String
    let version: Int
    let files: [String: Entry]

    var totalBytes: Int64 { files.values.reduce(0) { $0 + $1.size } }
}

private final class DownloadProgress: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    private let handler: @Sendable (Int64) -> Void

    init(handler: @escaping @Sendable (Int64) -> Void) {
        self.handler = handler
    }

    nonisolated func urlSession(_ session: URLSession,
                                downloadTask: URLSessionDownloadTask,
                                didWriteData bytesWritten: Int64,
                                totalBytesWritten: Int64,
                                totalBytesExpectedToWrite: Int64) {
        handler(totalBytesWritten)
    }
}

@MainActor
final class VoiceModelStore: ObservableObject {
    static let shared = VoiceModelStore()
    static let folderName = "athena-pocket-tts-tr-v1"
    static let defaultBaseURL = "https://gitlab.com/projathena/athena/-/raw/main/voices"

    @Published private(set) var state: VoiceModelState = .missing
    @Published private(set) var installedBytes: Int64 = 0
    @Published var selected: VoiceProvider {
        didSet { UserDefaults.standard.set(selected.rawValue, forKey: VoiceDefaults.providerKey) }
    }
    @Published var baseURLString: String {
        didSet { UserDefaults.standard.set(baseURLString, forKey: VoiceDefaults.baseURLKey) }
    }

    private var task: Task<Void, Never>?

    init() {
        let defaults = UserDefaults.standard
        selected = VoiceProvider(rawValue: defaults.string(forKey: VoiceDefaults.providerKey) ?? "") ?? .system
        let saved = defaults.string(forKey: VoiceDefaults.baseURLKey) ?? ""
        let oldDefault = "https://gitlab.com/projathena/athena-voice/-/raw/main/athena-pocket-tts-tr-v1"
        baseURLString = saved.isEmpty || saved == oldDefault ? Self.defaultBaseURL : saved
        refreshStatus()
    }

    var rootURL: URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        return base.appendingPathComponent("AthenaVoice", isDirectory: true)
            .appendingPathComponent(Self.folderName, isDirectory: true)
    }

    var isReady: Bool { state == .ready }

    var effectiveProvider: VoiceProvider {
        if selected.needsModel && !isReady { return .system }
        return selected
    }

    var needsDownloadForSelection: Bool {
        selected.needsModel && !isReady
    }

    var sizeLabel: String {
        let formatter = ByteCountFormatter()
        formatter.countStyle = .file
        return formatter.string(fromByteCount: installedBytes)
    }

    func refreshStatus() {
        let manager = FileManager.default
        guard manager.fileExists(atPath: rootURL.appendingPathComponent("manifest.json").path) else {
            state = .missing
            installedBytes = 0
            return
        }
        let files = (try? manager.contentsOfDirectory(atPath: rootURL.path)) ?? []
        guard files.contains("lm_main.int8.onnx"),
              files.contains("lm_flow.int8.onnx"),
              files.contains("encoder.int8.onnx"),
              files.contains("decoder.int8.onnx"),
              files.contains("text_conditioner.onnx"),
              files.contains("vocab.json"),
              files.contains("token_scores.json"),
              manager.fileExists(atPath: rootURL.appendingPathComponent("voices/male_3.wav").path),
              manager.fileExists(atPath: rootURL.appendingPathComponent("voices/female_3.wav").path) else {
            state = .missing
            installedBytes = 0
            return
        }
        var total: Int64 = 0
        if let enumerator = manager.enumerator(at: rootURL, includingPropertiesForKeys: [.fileSizeKey]) {
            for case let url as URL in enumerator {
                if let size = try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize {
                    total += Int64(size)
                }
            }
        }
        installedBytes = total
        state = .ready
    }

    func setBaseURL(_ value: String) {
        let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
        baseURLString = trimmed.isEmpty ? Self.defaultBaseURL : trimmed
        refreshStatus()
    }

    func download() {
        guard !state.isBusy else { return }
        task?.cancel()
        task = Task { [weak self] in
            guard let self else { return }
            await self.runDownload()
        }
    }

    func cancelDownload() {
        task?.cancel()
        task = nil
        state = .missing
        refreshStatus()
    }

    func delete() {
        task?.cancel()
        task = nil
        PocketTTSEngine.shared.unload()
        try? FileManager.default.removeItem(at: rootURL)
        installedBytes = 0
        state = .missing
        if selected.needsModel { selected = .system }
    }

    private func runDownload() async {
        let manager = FileManager.default
        let parent = rootURL.deletingLastPathComponent()
        let tempDir = parent.appendingPathComponent("tmp-\(UUID().uuidString)", isDirectory: true)
        state = .downloading(0)

        do {
            try manager.createDirectory(at: parent, withIntermediateDirectories: true)
            try? manager.createDirectory(at: tempDir, withIntermediateDirectories: true)

            let baseURL = baseURLString.hasSuffix("/") ? String(baseURLString.dropLast()) : baseURLString
            guard let manifestURL = URL(string: baseURL + "/manifest.json") else {
                throw VoiceModelError.badURL
            }
            let manifestData = try await fetch(manifestURL)
            let manifest = try JSONDecoder().decode(VoiceManifest.self, from: manifestData)
            let expectedFiles: Set<String> = [
                "decoder.int8.onnx",
                "encoder.int8.onnx",
                "lm_flow.int8.onnx",
                "lm_main.int8.onnx",
                "text_conditioner.onnx",
                "token_scores.json",
                "vocab.json",
                "voices/female_3.wav",
                "voices/male_3.wav",
            ]
            guard manifest.name == Self.folderName,
                  manifest.version == 1,
                  Set(manifest.files.keys) == expectedFiles,
                  manifest.files.values.allSatisfy({ $0.size > 0 && $0.sha256.count == 64 && $0.sha256.allSatisfy(\.isHexDigit) }) else {
                throw VoiceModelError.invalidManifest
            }
            try manifestData.write(to: tempDir.appendingPathComponent("manifest.json"))

            let total = max(1, manifest.totalBytes)
            var done: Int64 = 0

            for name in manifest.files.keys.sorted() {
                try Task.checkCancellation()
                guard let entry = manifest.files[name] else { continue }
                guard let url = URL(string: baseURL + "/" + name) else {
                    throw VoiceModelError.badURL
                }
                let destination = tempDir.appendingPathComponent(name)
                try manager.createDirectory(at: destination.deletingLastPathComponent(),
                                            withIntermediateDirectories: true)
                let base = done
                let downloaded = try await downloadFile(url, to: destination, expected: entry.size) { written in
                    let overall = Double(base + written) / Double(total)
                    Task { @MainActor [weak self] in
                        guard let self, self.state.isBusy else { return }
                        self.state = .downloading(min(0.99, max(0, overall)))
                    }
                }
                if downloaded != entry.size {
                    throw VoiceModelError.sizeMismatch(name)
                }
                state = .verifying
                let digest = try sha256(of: destination)
                guard digest.caseInsensitiveCompare(entry.sha256) == .orderedSame else {
                    throw VoiceModelError.hashMismatch(name)
                }
                done += entry.size
            }

            try Task.checkCancellation()
            var values = URLResourceValues()
            values.isExcludedFromBackup = true
            var mutableTemp = tempDir
            try? mutableTemp.setResourceValues(values)

            if manager.fileExists(atPath: rootURL.path) {
                try manager.removeItem(at: rootURL)
            }
            try manager.moveItem(at: tempDir, to: rootURL)

            var rootValues = URLResourceValues()
            rootValues.isExcludedFromBackup = true
            var mutableRoot = rootURL
            try? mutableRoot.setResourceValues(rootValues)

            refreshStatus()
            if state != .ready { state = .ready }
        } catch is CancellationError {
            try? manager.removeItem(at: tempDir)
            state = .missing
        } catch {
            try? manager.removeItem(at: tempDir)
            state = .failed(error.localizedDescription)
        }
    }

    private func fetch(_ url: URL) async throws -> Data {
        var request = URLRequest(url: url)
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.timeoutInterval = 60
        let (data, response) = try await URLSession.shared.data(for: request)
        try validate(response)
        return data
    }

    private func downloadFile(_ url: URL,
                              to destination: URL,
                              expected: Int64,
                              progress: @escaping @Sendable (Int64) -> Void) async throws -> Int64 {
        var request = URLRequest(url: url)
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.timeoutInterval = 300
        let delegate = DownloadProgress(handler: progress)
        let (tempURL, response) = try await URLSession.shared.download(for: request, delegate: delegate)
        try validate(response)
        let manager = FileManager.default
        if manager.fileExists(atPath: destination.path) {
            try manager.removeItem(at: destination)
        }
        try manager.moveItem(at: tempURL, to: destination)
        let attributes = try manager.attributesOfItem(atPath: destination.path)
        return (attributes[.size] as? NSNumber)?.int64Value ?? expected
    }

    private func validate(_ response: URLResponse) throws {
        guard let http = response as? HTTPURLResponse else { return }
        guard (200...299).contains(http.statusCode) else {
            throw VoiceModelError.http(http.statusCode)
        }
    }

    private func sha256(of url: URL) throws -> String {
        let handle = try FileHandle(forReadingFrom: url)
        defer { try? handle.close() }
        var hasher = SHA256()
        while true {
            let chunk = try handle.read(upToCount: 1 << 20)
            guard let chunk, !chunk.isEmpty else { break }
            hasher.update(data: chunk)
        }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
    }
}

enum VoiceModelError: LocalizedError {
    case badURL
    case invalidManifest
    case http(Int)
    case sizeMismatch(String)
    case hashMismatch(String)

    var errorDescription: String? {
        switch self {
        case .badURL: return "Model adresi geçersiz."
        case .invalidManifest: return "Model manifest dosyası geçersiz."
        case .http(let code): return "Sunucu \(code) döndürdü."
        case .sizeMismatch(let name): return "\(name) eksik indi."
        case .hashMismatch(let name): return "\(name) doğrulanamadı."
        }
    }
}
