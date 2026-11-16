import Foundation

enum TurkishEmotion {
    static let tags = ["mutlu", "üzgün", "kızgın", "şaşkın", "sakin"]

    static let aliases: [String: String] = [
        "happy": "mutlu", "sad": "üzgün", "angry": "kızgın",
        "surprised": "şaşkın", "calm": "sakin",
    ]

    static let neutral: Set<String> = ["", "neutral", "nötr", "none"]

    static func resolve(_ emotion: String?) -> String? {
        guard let emotion else { return nil }
        let key = emotion.trimmingCharacters(in: .whitespaces)
            .trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
            .trimmingCharacters(in: .whitespaces)
            .trLower
        if neutral.contains(key) { return nil }
        let tag = aliases[key] ?? key
        return tags.contains(tag) ? tag : nil
    }
}

struct TurkishTextFrontend {
    static let transliterate: [Character: String] = [
        "w": "v", "W": "V", "x": "ks", "X": "Ks", "q": "k", "Q": "K",
        "/": " ", "@": " et ",
    ]

    static let leadingTag = regex("^\\s*\\[([^\\]]*)\\]\\s*")
    static let sentenceEnd = regex("(?<=[.!?…])\\s+")
    static let firstWord = regex(
        "^([\"'(«]*)([A-ZÇĞİÖŞÜ][a-zçğıöşüâîû]+)(.*)$",
        [.dotMatchesLineSeparators])

    static let fallbackKnown = Set("!\"',-.:;?ABCDEFGHIJKLMNOPRSTUVYZ[]abcdefghijklmnoprstuvyzÂÇÎÖÛÜâçîöûüĞğİıŞş")

    let known: Set<Character>
    let pronunciations: [String: String]

    init(known: Set<Character> = TurkishTextFrontend.fallbackKnown,
         pronunciations: [String: String] = [:]) {
        self.known = known
        self.pronunciations = pronunciations
    }

    func knows(_ ch: Character) -> Bool {
        known.contains(ch)
    }

    func fitAlphabet(_ text: String) -> String {
        var out = ""
        for ch in text {
            if let replacement = Self.transliterate[ch] {
                out += replacement
            } else if let digit = TurkishDigits.words[ch] {
                out += " \(digit) "
            } else if knows(ch) {
                out.append(ch)
            } else {
                out.append(" ")
            }
        }
        var fitted = replaceMatches(regex("\\s+"), in: out) { _, _ in " " }.trimmedSpaces
        fitted = replaceMatches(regex("\\s+([.,;:!?])"), in: fitted) { m, ns in
            ns.substring(with: m.range(at: 1))
        }
        return fitted
    }

    private static func lowerFirst(_ word: String) -> String {
        guard let first = word.first else { return word }
        let head: String
        switch first {
        case "İ": head = "i"
        case "I": head = "ı"
        default: head = String(first).lowercased()
        }
        return head + String(word.dropFirst())
    }

    func guardFirstWord(_ sentence: String, tagged: Bool) -> String {
        let ns = sentence as NSString
        guard let m = Self.firstWord.firstMatch(in: sentence, range: NSRange(location: 0, length: ns.length)) else {
            return sentence
        }
        let lead = ns.substring(with: m.range(at: 1))
        let word = ns.substring(with: m.range(at: 2))
        let rest = ns.substring(with: m.range(at: 3))
        return lead + (tagged ? "" : ", ") + Self.lowerFirst(word) + rest
    }

    func prepare(_ text: String, emotion: String? = nil) -> [String] {
        var body = text
        var resolved = emotion
        let ns = body as NSString
        if let m = Self.leadingTag.firstMatch(in: body, range: NSRange(location: 0, length: ns.length)) {
            let tag = ns.substring(with: m.range(at: 1))
            body = ns.substring(from: m.range.location + m.range.length)
            if resolved == nil {
                let key = tag.trimmingCharacters(in: .whitespaces).trLower
                if TurkishEmotion.tags.contains(key) { resolved = tag }
            }
        }
        let tag = TurkishEmotion.resolve(resolved)
        var normalized = TurkishNormalizer.normalize(body, pronunciations: pronunciations)
        normalized = fitAlphabet(normalized)
        var sentences: [String] = []
        for raw in replaceMatches(Self.sentenceEnd, in: normalized) { _, _ in "\u{1}" }.components(separatedBy: "\u{1}") {
            let sentence = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            if sentence.isEmpty { continue }
            if sentence.range(of: "\\w", options: .regularExpression) == nil { continue }
            let guarded = guardFirstWord(sentence, tagged: tag != nil)
            sentences.append(tag.map { "[\($0)] \(guarded)" } ?? guarded)
        }
        return sentences
    }
}
