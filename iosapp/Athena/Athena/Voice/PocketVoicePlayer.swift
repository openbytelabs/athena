import AVFoundation
import Foundation

final class PocketVoicePlayer: NSObject, AVAudioPlayerDelegate {
    private var player: AVAudioPlayer?
    private var completion: (() -> Void)?
    private var ticker: Timer?
    private var levels: [Double] = []
    private var step = 480

    var isPlaying: Bool { player?.isPlaying ?? false }

    static func wavData(samples: [Float], sampleRate: Int) -> Data {
        var data = Data()
        let channels: UInt16 = 1
        let bits: UInt16 = 16
        let rate = UInt32(max(8000, sampleRate))
        let byteRate = rate * UInt32(channels) * UInt32(bits / 8)
        let blockAlign = channels * (bits / 8)
        let payload = samples.count * 2
        func append<T: FixedWidthInteger>(_ value: T) {
            var little = value.littleEndian
            withUnsafeBytes(of: &little) { data.append(contentsOf: $0) }
        }
        data.append(contentsOf: Array("RIFF".utf8))
        append(UInt32(36 + payload))
        data.append(contentsOf: Array("WAVE".utf8))
        data.append(contentsOf: Array("fmt ".utf8))
        append(UInt32(16))
        append(UInt16(1))
        append(channels)
        append(rate)
        append(byteRate)
        append(blockAlign)
        append(bits)
        data.append(contentsOf: Array("data".utf8))
        append(UInt32(payload))
        var pcm = Data(capacity: payload)
        pcm.reserveCapacity(payload)
        for sample in samples {
            let clamped = max(-1.0, min(1.0, sample))
            var value = Int16(clamped * 32767.0).littleEndian
            withUnsafeBytes(of: &value) { pcm.append(contentsOf: $0) }
        }
        data.append(pcm)
        return data
    }

    @discardableResult
    func play(samples: [Float],
              sampleRate: Int,
              onLevel: @escaping (Double) -> Void,
              onFinish: @escaping () -> Void) -> Bool {
        stop()
        let data = Self.wavData(samples: samples, sampleRate: sampleRate)
        guard let created = try? AVAudioPlayer(data: data, fileTypeHint: AVFileType.wav.rawValue) else {
            return false
        }
        created.delegate = self
        created.prepareToPlay()
        guard created.play() else { return false }
        player = created
        completion = onFinish

        step = max(240, sampleRate / 50)
        var envelope: [Double] = []
        var index = 0
        while index < samples.count {
            let end = min(samples.count, index + step)
            var sum = 0.0
            for i in index..<end { sum += Double(samples[i] * samples[i]) }
            let rms = (sum / Double(end - index)).squareRoot()
            envelope.append(min(1.0, max(0.08, rms * 6.0)))
            index = end
        }
        levels = envelope

        ticker?.invalidate()
        ticker = Timer.scheduledTimer(withTimeInterval: 0.04, repeats: true) { [weak self] _ in
            guard let self, let player = self.player else { return }
            let position = Int(player.currentTime * Double(sampleRate)) / self.step
            if position >= 0 && position < self.levels.count {
                onLevel(self.levels[position])
            }
        }
        return true
    }

    func stop() {
        ticker?.invalidate()
        ticker = nil
        player?.stop()
        player = nil
        completion = nil
        levels = []
    }

    nonisolated func audioPlayerDidFinishPlaying(_ player: AVAudioPlayer, successfully flag: Bool) {
        Task { @MainActor [weak self] in
            guard let self else { return }
            self.ticker?.invalidate()
            self.ticker = nil
            self.player = nil
            let finish = self.completion
            self.completion = nil
            finish?()
        }
    }
}
