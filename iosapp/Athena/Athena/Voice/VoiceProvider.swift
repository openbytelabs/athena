import Foundation

enum VoiceProvider: String, CaseIterable, Identifiable {
    case system
    case male3 = "male_3"
    case female3 = "female_3"

    var id: String { rawValue }

    var title: String {
        switch self {
        case .system: return "iOS Sistem Sesi"
        case .male3: return "Athena Male 3"
        case .female3: return "Athena Female 3"
        }
    }

    var detail: String {
        switch self {
        case .system: return "Cihazın Türkçe sesi. Model indirmeden çalışır."
        case .male3: return "Erkek ses. Tamamen cihaz üzerinde, çevrimdışı."
        case .female3: return "Kadın ses. Tamamen cihaz üzerinde, çevrimdışı."
        }
    }

    var previewResource: String? {
        switch self {
        case .system: return nil
        case .male3: return "male_3"
        case .female3: return "female_3"
        }
    }

    var referenceFile: String? {
        switch self {
        case .system: return nil
        case .male3: return "voices/male_3.wav"
        case .female3: return "voices/female_3.wav"
        }
    }

    var needsModel: Bool { self != .system }

    var symbol: String {
        switch self {
        case .system: return "iphone"
        case .male3: return "person.wave.2"
        case .female3: return "person.wave.2.fill"
        }
    }
}

enum VoiceDefaults {
    static let providerKey = "athena-voice-provider"
    static let baseURLKey = "athena-voice-model-base-url"
}
