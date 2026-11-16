import Foundation
import SherpaOnnxC

struct PocketModelPaths {
    let lmFlow: String
    let lmMain: String
    let encoder: String
    let decoder: String
    let textConditioner: String
    let vocabJSON: String
    let tokenScoresJSON: String
}

final class SherpaPocketTts {
    private var handle: OpaquePointer?
    private var retained: [UnsafeMutablePointer<Int8>?] = []

    init?(paths: PocketModelPaths, threads: Int32) {
        func keep(_ string: String) -> UnsafeMutablePointer<Int8>? {
            let pointer = strdup(string)
            retained.append(pointer)
            return pointer
        }

        var config = SherpaOnnxOfflineTtsConfig()
        config.model.num_threads = threads
        config.model.debug = 0
        config.model.provider = keep("cpu").map { UnsafePointer($0) }
        config.model.pocket = SherpaOnnxOfflineTtsPocketModelConfig(
            lm_flow: keep(paths.lmFlow),
            lm_main: keep(paths.lmMain),
            encoder: keep(paths.encoder),
            decoder: keep(paths.decoder),
            text_conditioner: keep(paths.textConditioner),
            vocab_json: keep(paths.vocabJSON),
            token_scores_json: keep(paths.tokenScoresJSON),
            voice_embedding_cache_capacity: 8
        )
        config.silence_scale = 1.0
        config.max_num_sentences = 1

        guard let created = SherpaOnnxCreateOfflineTts(&config) else {
            return nil
        }
        handle = created
    }

    deinit {
        if let handle {
            SherpaOnnxDestroyOfflineTts(handle)
        }
        for pointer in retained {
            free(pointer)
        }
    }

    var sampleRate: Int {
        guard let handle else { return 24000 }
        return Int(SherpaOnnxOfflineTtsSampleRate(handle))
    }

    func generate(text: String,
                  reference: [Float],
                  referenceSampleRate: Int,
                  numSteps: Int32,
                  extra: [String: Any]) -> [Float] {
        guard let handle else { return [] }
        let extraJSON: String
        if let data = try? JSONSerialization.data(withJSONObject: extra, options: []),
           let string = String(data: data, encoding: .utf8) {
            extraJSON = string
        } else {
            extraJSON = "{}"
        }

        var result: [Float] = []
        text.withCString { textPointer in
            extraJSON.withCString { extraPointer in
                reference.withUnsafeBufferPointer { referenceBuffer in
                    var config = SherpaOnnxGenerationConfig()
                    config.silence_scale = 1.0
                    config.speed = 1.0
                    config.sid = 0
                    config.reference_audio = referenceBuffer.baseAddress
                    config.reference_audio_len = Int32(referenceBuffer.count)
                    config.reference_sample_rate = Int32(referenceSampleRate)
                    config.num_steps = numSteps
                    config.extra = extraPointer

                    guard let audio = SherpaOnnxOfflineTtsGenerateWithConfig(
                        handle, textPointer, &config, nil, nil) else {
                        return
                    }
                    let count = Int(audio.pointee.n)
                    if count > 0, let samples = audio.pointee.samples {
                        result = Array(UnsafeBufferPointer(start: samples, count: count))
                    }
                    SherpaOnnxDestroyOfflineTtsGeneratedAudio(audio)
                }
            }
        }
        return result
    }
}

enum SherpaWave {
    static func read(_ path: String) -> (samples: [Float], sampleRate: Int)? {
        guard let wave = SherpaOnnxReadWave(path) else { return nil }
        let info = wave.pointee
        var samples: [Float] = []
        if info.num_samples > 0, let pointer = info.samples {
            samples = Array(UnsafeBufferPointer(start: pointer, count: Int(info.num_samples)))
        }
        let rate = Int(info.sample_rate)
        SherpaOnnxFreeWave(wave)
        return (samples, rate)
    }
}
