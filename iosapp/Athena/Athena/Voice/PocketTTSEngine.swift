import Foundation

enum PocketTTSError: LocalizedError {
    case notInstalled
    case loadFailed
    case emptyText
    case noAudio

    var errorDescription: String? {
        switch self {
        case .notInstalled: return "Ses modeli yüklü değil."
        case .loadFailed: return "Ses modeli açılamadı."
        case .emptyText: return "Söylenecek metin yok."
        case .noAudio: return "Ses üretilemedi."
        }
    }
}

final class PocketTTSEngine {
    static let shared = PocketTTSEngine()

    private let queue = DispatchQueue(label: "com.projectathena.pocket-tts", qos: .userInitiated)
    private var engine: SherpaPocketTts?
    private var frontend: TurkishTextFrontend?
    private var loadedRoot: String?
    private var references: [String: (samples: [Float], rate: Int)] = [:]

    private init() {}

    func prepare(root: URL) async throws {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<Void, Error>) in
            queue.async {
                do {
                    try self.loadLocked(root: root)
                    continuation.resume()
                } catch {
                    continuation.resume(throwing: error)
                }
            }
        }
    }

    func synthesize(text: String,
                    provider: VoiceProvider,
                    root: URL) async throws -> (samples: [Float], sampleRate: Int) {
        try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<(samples: [Float], sampleRate: Int), Error>) in
            queue.async {
                do {
                    try self.loadLocked(root: root)
                    guard let engine = self.engine, let frontend = self.frontend else {
                        throw PocketTTSError.loadFailed
                    }
                    guard let referenceFile = provider.referenceFile else {
                        throw PocketTTSError.notInstalled
                    }
                    let referenceURL = root.appendingPathComponent(referenceFile)
                    let reference: (samples: [Float], rate: Int)
                    if let cached = self.references[referenceFile] {
                        reference = cached
                    } else {
                        guard let loaded = SherpaWave.read(referenceURL.path) else {
                            throw PocketTTSError.notInstalled
                        }
                        self.references[referenceFile] = (samples: loaded.samples, rate: loaded.sampleRate)
                        reference = (samples: loaded.samples, rate: loaded.sampleRate)
                    }

                    let sentences = frontend.prepare(text)
                    guard !sentences.isEmpty else { throw PocketTTSError.emptyText }
                    let joined = sentences.joined(separator: " ")
                    guard joined.range(of: "\\w", options: .regularExpression) != nil else {
                        throw PocketTTSError.emptyText
                    }

                    let words = joined.split(separator: " ").count
                    let frames = max(180, min(2600, Int((Double(words) + 2.0) * 25.0)))
                    let extra: [String: Any] = [
                        "max_frames": frames,
                        "frames_after_eos": 3,
                        "temperature": 0.3,
                        "chunk_size": 15,
                        "seed": -1,
                        "max_reference_audio_len": 10.0,
                        "min_char_in_sentence": 0,
                        "max_char_in_sentence": 320,
                    ]

                    let audio = engine.generate(text: joined,
                                                reference: reference.samples,
                                                referenceSampleRate: reference.rate,
                                                numSteps: 1,
                                                extra: extra)
                    guard !audio.isEmpty else { throw PocketTTSError.noAudio }
                    continuation.resume(returning: (audio, engine.sampleRate))
                } catch {
                    continuation.resume(throwing: error)
                }
            }
        }
    }

    func unload() {
        queue.sync {
            engine = nil
            frontend = nil
            loadedRoot = nil
            references.removeAll()
        }
    }

    private func loadLocked(root: URL) throws {
        let key = root.path
        if engine != nil, loadedRoot == key { return }

        engine = nil
        frontend = nil
        references.removeAll()

        let paths = PocketModelPaths(
            lmFlow: root.appendingPathComponent("lm_flow.int8.onnx").path,
            lmMain: root.appendingPathComponent("lm_main.int8.onnx").path,
            encoder: root.appendingPathComponent("encoder.int8.onnx").path,
            decoder: root.appendingPathComponent("decoder.int8.onnx").path,
            textConditioner: root.appendingPathComponent("text_conditioner.onnx").path,
            vocabJSON: root.appendingPathComponent("vocab.json").path,
            tokenScoresJSON: root.appendingPathComponent("token_scores.json").path
        )

        let fileManager = FileManager.default
        for path in [paths.lmFlow, paths.lmMain, paths.encoder, paths.decoder,
                     paths.textConditioner, paths.vocabJSON, paths.tokenScoresJSON] {
            guard fileManager.fileExists(atPath: path) else {
                throw PocketTTSError.notInstalled
            }
        }

        let threads = Int32(max(2, min(4, ProcessInfo.processInfo.activeProcessorCount)))
        guard let created = SherpaPocketTts(paths: paths, threads: threads) else {
            throw PocketTTSError.loadFailed
        }

        let known = Self.knownCharacters(vocabPath: paths.vocabJSON)
        engine = created
        frontend = TurkishTextFrontend(known: known)
        loadedRoot = key
    }

    private static func knownCharacters(vocabPath: String) -> Set<Character> {
        guard let data = FileManager.default.contents(atPath: vocabPath),
              let table = try? JSONSerialization.jsonObject(with: data) as? [String: Int] else {
            return TurkishTextFrontend.fallbackKnown
        }
        var known = Set<Character>()
        for key in table.keys where key.count == 1 {
            if let ch = key.first { known.insert(ch) }
        }
        return known.isEmpty ? TurkishTextFrontend.fallbackKnown : known
    }
}
