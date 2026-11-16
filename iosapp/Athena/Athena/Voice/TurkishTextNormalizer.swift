import Foundation

enum TurkishDigits {
    static let words: [Character: String] = [
        "0": "sıfır", "1": "bir", "2": "iki", "3": "üç", "4": "dört",
        "5": "beş", "6": "altı", "7": "yedi", "8": "sekiz", "9": "dokuz",
    ]

    static let ones = ["", "bir", "iki", "üç", "dört", "beş", "altı", "yedi", "sekiz", "dokuz"]
    static let tens = ["", "on", "yirmi", "otuz", "kırk", "elli", "altmış", "yetmiş", "seksen", "doksan"]
    static let scales = ["", " bin", " milyon", " milyar", " trilyon"]

    static func spell(_ digits: String) -> String {
        digits.compactMap { words[$0] }.joined(separator: " ")
    }

    static func three(_ n: Int) -> String {
        let h = n / 100
        let t = (n % 100) / 10
        let o = n % 10
        var parts: [String] = []
        if h > 0 { parts.append(h == 1 ? "yüz" : ones[h] + " yüz") }
        if t > 0 { parts.append(tens[t]) }
        if o > 0 { parts.append(ones[o]) }
        return parts.joined(separator: " ")
    }

    static func cardinal(_ value: Int64) -> String {
        if value == 0 { return "sıfır" }
        let sign = value < 0 ? "eksi " : ""
        var n = value.magnitude
        if n >= 1_000_000_000_000_000 { return sign + spell(String(n)) }
        var parts: [String] = []
        var scale = 0
        while n > 0 {
            let val = Int(n % 1000)
            n /= 1000
            if val > 0 {
                if scale == 1 && val == 1 {
                    parts.append("bin")
                } else {
                    parts.append((three(val) + scales[scale]).trimmedSpaces)
                }
            }
            scale += 1
        }
        return sign + parts.reversed().joined(separator: " ")
    }

    static let ordinalLast: [String: String] = [
        "bir": "birinci", "iki": "ikinci", "üç": "üçüncü", "dört": "dördüncü", "beş": "beşinci",
        "altı": "altıncı", "yedi": "yedinci", "sekiz": "sekizinci", "dokuz": "dokuzuncu",
        "on": "onuncu", "yirmi": "yirminci", "otuz": "otuzuncu", "kırk": "kırkıncı", "elli": "ellinci",
        "altmış": "altmışıncı", "yetmiş": "yetmişinci", "seksen": "sekseninci", "doksan": "doksanıncı",
        "yüz": "yüzüncü", "bin": "bininci", "milyon": "milyonuncu", "milyar": "milyarıncı",
        "trilyon": "trilyonuncu", "sıfır": "sıfırıncı",
    ]

    static func ordinal(_ n: Int64) -> String {
        var words = cardinal(n).split(separator: " ").map(String.init)
        guard !words.isEmpty else { return "" }
        let last = words.removeLast()
        words.append(ordinalLast[last] ?? last + "inci")
        return words.joined(separator: " ")
    }

    static let vowels = Set("aeıioöuü")
    static let voiceless = Set("fstkçşhp")

    static func lastVowel(_ word: String) -> Character {
        for ch in word.reversed() where vowels.contains(ch) { return ch }
        return "a"
    }

    static func harmony(_ word: String, _ back: String, _ front: String) -> String {
        "aıou".contains(lastVowel(word)) ? back : front
    }

    static func genitive(_ word: String) -> String {
        let suffix: [Character: String] = ["a": "ın", "ı": "ın", "e": "in", "i": "in",
                                           "o": "un", "u": "un", "ö": "ün", "ü": "ün"]
        let tail = suffix[lastVowel(word)] ?? "ın"
        return vowels.contains(word.last ?? "a") ? word + "n" + tail : word + tail
    }

    static func dative(_ word: String) -> String {
        let suffix = harmony(word, "a", "e")
        return vowels.contains(word.last ?? "a") ? word + "y" + suffix : word + suffix
    }

    static func locative(_ word: String) -> String {
        guard let last = word.last else { return word }
        if vowels.contains(last) { return word + harmony(word, "da", "de") }
        if voiceless.contains(last) { return word + harmony(word, "ta", "te") }
        return word + harmony(word, "da", "de")
    }

    static func distributive(_ word: String) -> String {
        guard let last = word.last else { return word }
        if vowels.contains(last) { return word + harmony(word, "şar", "şer") }
        return word + harmony(word, "ar", "er")
    }
}

extension String {
    var trimmedSpaces: String {
        trimmingCharacters(in: .whitespaces)
    }

    var trLower: String {
        replacingOccurrences(of: "I", with: "ı").replacingOccurrences(of: "İ", with: "i").lowercased()
    }

    var trTitle: String {
        guard let first = first else { return self }
        return String(first) + String(dropFirst()).trLower
    }

    var trCapitalized: String {
        guard let first = first else { return self }
        let head = first == "i" ? "İ" : String(first).uppercased()
        return head + String(dropFirst())
    }

    func regexEscaped() -> String {
        var out = ""
        for ch in self {
            if "[\\^$.|?*+(){}]".contains(ch) { out.append("\\") }
            out.append(ch)
        }
        return out
    }
}

func regex(_ pattern: String, _ options: NSRegularExpression.Options = []) -> NSRegularExpression {
    do {
        return try NSRegularExpression(pattern: pattern, options: options)
    } catch {
        return try! NSRegularExpression(pattern: "\\b\\B")
    }
}

func replaceMatches(_ rx: NSRegularExpression,
                    in text: String,
                    _ body: (NSTextCheckingResult, NSString) -> String) -> String {
    let ns = text as NSString
    var out = ""
    var last = 0
    for m in rx.matches(in: text, range: NSRange(location: 0, length: ns.length)) {
        if m.range.location < last { continue }
        out += ns.substring(with: NSRange(location: last, length: m.range.location - last))
        out += body(m, ns)
        last = m.range.location + m.range.length
    }
    out += ns.substring(from: last)
    return out
}

func alternate(_ keys: [String]) -> String {
    keys.sorted { $0.count > $1.count }.map { $0.regexEscaped() }.joined(separator: "|")
}

func lookupCI(_ table: [String: String], _ key: String) -> String {
    if let exact = table[key] { return exact }
    let low = key.lowercased()
    for (k, v) in table where k.lowercased() == low { return v }
    return key
}

enum TurkishNormalizer {
    static let digitWords = TurkishDigits.words

    static let defaultPronunciations = ["WhatsApp": "Vatsap"]

    static let phoneKeys = [
        "+", "(", ")", "0", "1", "2", "3", "4", "5", "6", "7", "8", "9",
    ]

    static let phoneRegex = regex(
        "\\+\\d[\\d\\s\\-\\.\\(\\)]{6,}\\d"
        + "|\\(0?\\d{2,4}\\)[\\s\\-\\.]?\\d[\\d\\s\\-\\.]{4,}\\d"
        + "|(?<!\\d[.,])\\b0\\d{2,4}[\\s\\-\\.]?\\d{2,4}[\\s\\-\\.]?\\d{2,4}[\\s\\-\\.]?\\d{2,4}\\b"
        + "|\\b\\d{7,}\\b")

    static let minPhoneDigits = 7

    static let decimalRegex = regex("(?<!\\d)(\\d+),(\\d+)(?!\\d)")
    static let intRegex = regex("\\d+")
    static let hhmm = "([01]?\\d|2[0-3]):([0-5]\\d)"
    static let timeRangeRegex = regex("\\b" + hhmm + "\\s*[-–]\\s*" + hhmm + "\\b")
    static let timeRegex = regex("\\b" + hhmm + "\\b")

    static let units: [String: String] = [
        "kWh": "kilovat saat", "MWh": "megavat saat", "Wh": "vat saat",
        "kW": "kilovat", "MW": "megavat", "W": "vat",
        "kV": "kilovolt", "V": "volt", "mA": "miliamper", "A": "amper",
        "kHz": "kilohertz", "MHz": "megahertz", "Hz": "hertz",
        "kg": "kilogram", "mg": "miligram", "g": "gram",
        "km": "kilometre", "cm": "santimetre", "mm": "milimetre",
        "m³": "metreküp", "m²": "metrekare", "m": "metre",
        "mL": "mililitre", "L": "litre",
        "°C": "santigrat derece", "°F": "fahrenhayt derece",
        "dk": "dakika", "sn": "saniye", "ms": "milisaniye",
        "KB": "kilobayt", "MB": "megabayt", "GB": "gigabayt", "TB": "terabayt",
        "byte": "bayt", "bit": "bit",
        "kişi": "kişi", "SMS": "kısa mesaj",
    ]

    static let rateUnits: [String: String] = [
        "Gbps": "saniyede gigabit", "Mbps": "saniyede megabit", "Kbps": "saniyede kilobit",
    ]

    static let locativeUnits: [String: String] = [
        "saat": "saatte", "saniye": "saniyede", "dakika": "dakikada", "kilometre": "kilometrede",
        "metrekare": "metrekarede", "mililitre": "mililitrede", "litre": "litrede",
    ]

    static let timeDenoms: [String: String] = [
        "sa": "saat", "saat": "saat", "s": "saniye", "sn": "saniye", "dk": "dakika", "h": "saat",
    ]

    static let currencies: [String: String] = [
        "TL": "Türk lirası", "₺": "Türk lirası",
        "USD": "Amerikan doları", "$": "Amerikan doları",
        "EUR": "avro", "€": "avro",
        "GBP": "İngiliz sterlini", "£": "İngiliz sterlini",
    ]

    static let num = "\\d+(?:[.,]\\d+)?"

    static let perUnitRegex = regex(
        "(" + num + ")\\s*(" + alternate(Array(currencies.keys)) + ")\\s*/\\s*("
        + alternate(Array(units.keys)) + ")\\b", [.caseInsensitive])

    static let unitAfterNumRegex = regex(
        "(" + num + ")\\s*(" + alternate(Array(units.keys)) + ")\\b", [.caseInsensitive])

    static let bareUnitExclude: Set<String> = ["kişi", "bit", "byte", "m", "g", "s", "L", "B"]

    static let bareUnitKeys: [String] = units.keys.filter {
        $0.count >= 2 && ($0.first?.isLetter == true || $0.first?.isNumber == true)
            && !bareUnitExclude.contains($0)
    }

    static let bareUnitRegex = regex("\\b(" + alternate(bareUnitKeys) + ")\\b")

    static let rateUnitRegex = regex("(" + num + ")\\s*(" + alternate(Array(rateUnits.keys)) + ")\\b")

    static let perQtyRegex = regex(
        "(" + num + ")\\s*(" + alternate(Array(units.keys)) + ")\\s*/\\s*(" + num + ")\\s*("
        + alternate(Array(units.keys)) + ")\\b", [.caseInsensitive])

    static let perUnitRateRegex = regex(
        "(" + num + ")\\s*(" + alternate(Array(units.keys)) + ")\\s*/\\s*("
        + alternate(Array(units.keys) + Array(timeDenoms.keys)) + ")\\b", [.caseInsensitive])

    static let abbreviations: [String: String] = [
        "T.C.": "Türkiye Cumhuriyeti", "Dr.": "Doktor", "Prof.": "Profesör", "Doç.": "Doçent",
        "Av.": "Avukat", "vb.": "ve benzeri", "vd.": "ve diğerleri", "vs.": "vesaire",
        "örn.": "örneğin", "yakl.": "yaklaşık", "Cad.": "Caddesi", "Sok.": "Sokağı",
        "Mah.": "Mahallesi", "Apt.": "Apartmanı", "No.": "numara", "No:": "numara",
        "A.Ş.": "Anonim Şirketi", "Ltd.": "Limited", "Şti.": "Şirketi", "Tel:": "telefon",
        "bkz.": "bakınız",
    ]

    static let institutions: [String: String] = [
        "EPDK": "Enerji Piyasası Düzenleme Kurumu",
        "TEDAŞ": "Türkiye Elektrik Dağıtım Anonim Şirketi",
        "TEİAŞ": "Türkiye Elektrik İletim Anonim Şirketi",
        "EPİAŞ": "Enerji Piyasaları İşletme Anonim Şirketi",
        "TBMM": "Türkiye Büyük Millet Meclisi",
        "YÖK": "Yükseköğretim Kurulu",
        "TÜİK": "Türkiye İstatistik Kurumu",
        "PTT": "Posta ve Telgraf Teşkilatı",
    ]

    static let techAcronyms: [String: String] = [
        "API": "uygulama programlama arayüzü", "AI": "yapay zekâ",
        "TTS": "metinden konuşmaya dönüştürme", "SMS": "kısa mesaj",
        "GPS": "küresel konumlandırma sistemi",
        "IBAN": "uluslararası banka hesap numarası", "ATM": "bankamatik",
        "TC": "Türkiye Cumhuriyeti",
    ]

    static let abbrevRegex = regex(alternate(Array(abbreviations.keys)))
    static let institutionRegex = regex("\\b(" + alternate(Array(institutions.keys)) + ")\\b")
    static let techRegex = regex("\\b(" + alternate(Array(techAcronyms.keys)) + ")\\b")

    static let mathOps: [String: String] = [
        "+": "artı", "×": "çarpı", "*": "çarpı", "÷": "bölü", "/": "bölü",
        "=": "eşittir", ">": "büyüktür", "<": "küçüktür",
        "≥": "büyük veya eşittir", "≤": "küçük veya eşittir", "≠": "eşit değildir", "±": "artı eksi",
    ]

    static let mathBetweenRegex = regex(
        "(?:^|(?<=[\\d\\w]))\\s*(" + alternate(mathOps.keys.filter { $0 != "/" }) + ")\\s*(?=[\\d\\w])")

    static let infinityRegex = regex("∞")
    static let permilleRegex = regex("‰\\s*(\\d+(?:,\\d+)?)")
    static let ampersandRegex = regex("\\s*&\\s*")
    static let hashNumRegex = regex("#\\s*(?=\\d)")
    static let dropSymbolsRegex = regex("[©®™\\\\|`~^{}\\[\\]<>]")
    static let htmlTagRegex = regex("<[^<>]{1,40}>")
    static let underscoreRegex = regex("_+")
    static let strayStarRegex = regex("\\*+")
    static let quotesRegex = regex("[\"“”„«»]")
    static let parensRegex = regex("[()]")
    static let ellipsisRegex = regex("…|\\.{3,}")

    static let currencySymbolKeys = currencies.keys.filter { !$0.allSatisfy { $0.isLetter } }
    static let currencyWordKeys = currencies.keys.filter { $0.allSatisfy { $0.isLetter } }

    static let currencySymbolRegex = regex("(" + alternate(currencySymbolKeys) + ")\\s*(" + num + ")")
    static let currencyWordRegex = regex("\\b(" + alternate(currencyWordKeys) + ")\\b")

    static let ordinalNouns = [
        "sokak", "sok", "cadde", "cad", "bulvar", "blok", "kat", "daire", "yüzyıl", "yy", "bölüm",
        "madde", "sayfa", "sınıf", "kısım", "bölge", "fıkra", "derece",
    ]

    static let ordinalContextRegex = regex(
        "\\b(\\d+)\\.\\s+(?=(?:" + ordinalNouns.joined(separator: "|") + ")\\b)", [.caseInsensitive])

    static let listMarkerRegex = regex("^([ \\t]*)(\\d+)[.)]\\s+", [.anchorsMatchLines])
    static let ordinalAposRegex = regex("\\b(\\d+)'(?:inci|ıncı|uncu|üncü|nci|ncı|ncu|ncü)\\b", [.caseInsensitive])
    static let distribAposRegex = regex("\\b(\\d+)'(?:ş?er|ş?ar)\\b", [.caseInsensitive])
    static let rangeRegex = regex("(?<![\\w-])([1-9]\\d{0,3})\\s*[-–]\\s*([1-9]\\d{0,3})(?![\\d-])")
    static let dotTimeRangeRegex = regex(
        "\\b([01]?\\d|2[0-3])\\.([0-5]\\d)\\s*[-–]\\s*([01]?\\d|2[0-3])\\.([0-5]\\d)\\b")
    static let minusRegex = regex("(?:^|(?<=[\\s(]))-(?=\\d)")
    static let plusRegex = regex("(?:^|(?<=[\\s(]))\\+(?=\\d)")
    static let approxRegex = regex("(?:^|(?<=[\\s(]))~\\s*(?=\\d)")
    static let fractionWords: [String: String] = ["1/2": "yarım", "1/4": "çeyrek"]
    static let fractionRegex = regex("(?<![\\d,./])([1-9]\\d?)\\s*/\\s*([1-9]\\d?)(?![\\d,./])")
    static let halfRegex = regex("(\\d+)\\s*½")
    static let ratioRegex = regex("\\b([1-9]\\d?):([1-9]\\d?)\\b(?=[^.!?]{0,24}oran)", [.caseInsensitive])
    static let superscripts: [Character: Int] = ["²": 2, "³": 3, "⁴": 4, "⁵": 5, "⁶": 6, "⁷": 7, "⁸": 8, "⁹": 9]
    static let powerRegex = regex("(\\d+)\\s*([²³⁴⁵⁶⁷⁸⁹])")
    static let rootRegex = regex("√\\s*(\\d+)")

    static let romanValues: [(String, Int)] = [("X", 10), ("IX", 9), ("V", 5), ("IV", 4), ("I", 1)]
    static let roman = "(?:X{0,3})(?:IX|IV|V?I{0,3})"
    static let romanAfterNounRegex = regex("\\b(Bölüm|Kısım|Cilt|Madde|Ek)\\s+(" + roman + ")\\b")
    static let romanOrdinalRegex = regex("\\b(" + roman + ")\\.\\s+(?=[A-ZÇĞİÖŞÜ])")
    static let romanCenturyRegex = regex("\\b(" + roman + ")\\.\\s*(?=yüzyıl)", [.caseInsensitive])

    static let aposGenitiveRegex = regex("(\\w+)['’](?:n[ıiuü]n|[ıiuü]n)\\b")
    static let apostropheRegex = regex("(\\w)['’](\\w)")
    static let strayApostropheRegex = regex("['’]")

    static let emojiRegex = regex(
        "[\u{1F000}-\u{1FAFF}\u{2190}-\u{21FF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}"
        + "\u{FE00}-\u{FE0F}\u{1F1E6}-\u{1F1FF}\u{24C2}\u{203C}\u{2049}\u{20E3}]+")

    static let multispaceRegex = regex("[ \t]{2,}")

    static let keepUpper: Set<String> = [
        "EPDK", "TEDAŞ", "TEİAŞ", "EPİAŞ", "TBMM", "YÖK", "TÜİK", "TTS", "SMS", "API", "GPS", "IBAN",
        "TC", "PTT", "ATM",
    ]
    static let upperWordRegex = regex("\\b[A-ZÇĞİÖŞÜ]{3,}\\b")
    static let romanOnlyRegex = regex("^[IVXLCDM]{1,6}$")

    static let months = ["", "Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
                         "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"]
    static let dateRegex = regex("\\b(0?[1-9]|[12]\\d|3[01])\\.(0?[1-9]|1[0-2])\\.((?:19|20)\\d{2})\\b")
    static let percentRegex = regex("%\\s*(\\d+(?:,\\d+)?)")
    static let thousandsRegex = regex("\\b(\\d{1,3})((?:\\.\\d{3})+)\\b")

    static func groupDigits(_ digits: String) -> [String] {
        let n = digits.count
        if n <= 4 { return [digits] }
        let sizes: [Int]
        if n == 11 && digits.first == "0" {
            sizes = [4, 3, 2, 2]
        } else if n == 10 {
            sizes = [3, 3, 2, 2]
        } else if n == 12 && digits.hasPrefix("90") {
            sizes = [2, 3, 3, 2, 2]
        } else {
            let head = n % 2 == 1 ? 3 : 2
            sizes = [head] + Array(repeating: 2, count: (n - head) / 2)
        }
        var groups: [String] = []
        var idx = digits.startIndex
        for size in sizes {
            let end = digits.index(idx, offsetBy: size, limitedBy: digits.endIndex) ?? digits.endIndex
            groups.append(String(digits[idx..<end]))
            idx = end
        }
        return groups
    }

    static func readGroup(_ group: String) -> String {
        let rest = String(group.drop(while: { $0 == "0" }))
        var words = Array(repeating: "sıfır", count: group.count - rest.count)
        if !rest.isEmpty, let value = Int64(rest) {
            words.append(TurkishDigits.cardinal(value))
        }
        return words.joined(separator: " ")
    }

    static func mergeRepeats(_ groups: [String]) -> [String] {
        var merged: [String] = []
        for group in groups {
            if let last = merged.last, last == group, group.first != "0", group.count * 2 <= 4 {
                merged[merged.count - 1] = last + group
            } else {
                merged.append(group)
            }
        }
        return merged
    }

    static func spellPhone(_ text: String) -> String {
        let digits = text.filter { $0.isNumber }
        if digits.count < minPhoneDigits { return text }
        let parts = text.components(separatedBy: CharacterSet.decimalDigits.inverted).filter { !$0.isEmpty }
        let groups = parts.flatMap { groupDigits($0) }
        return mergeRepeats(groups).map { readGroup($0) }.joined(separator: ", ")
    }

    static func romanToInt(_ roman: String) -> Int {
        var total = 0
        var idx = roman.uppercased().startIndex
        let upper = roman.uppercased()
        while idx < upper.endIndex {
            var matched = false
            for (sym, value) in romanValues where upper[idx...].hasPrefix(sym) {
                total += value
                idx = upper.index(idx, offsetBy: sym.count)
                matched = true
                break
            }
            if !matched { return 0 }
        }
        return total
    }

    static func stripEmoji(_ text: String) -> String {
        let removed = replaceMatches(emojiRegex, in: text) { _, _ in " " }
        let spaced = replaceMatches(multispaceRegex, in: removed) { _, _ in " " }
        return replaceMatches(regex("\\s+([.,!?;:])"), in: spaced) { m, ns in
            ns.substring(with: m.range(at: 1))
        }.trimmedSpaces
    }

    static func timeToWords(_ hour: String, _ minute: String) -> String {
        let h = Int(hour) ?? 0
        let m = Int(minute) ?? 0
        if h == 0 && m == 0 { return "gece yarısı" }
        return TurkishDigits.cardinal(Int64(h)) + (m > 0 ? " " + TurkishDigits.cardinal(Int64(m)) : "")
    }

    static func respell(_ text: String, _ pronunciations: [String: String]) -> String {
        var out = text
        for (word, spoken) in pronunciations {
            let w = word.trimmingCharacters(in: .whitespaces)
            let s = spoken.trimmingCharacters(in: .whitespaces)
            if w.isEmpty || s.isEmpty { continue }
            out = replaceMatches(regex("\\b" + w.regexEscaped() + "\\b", [.caseInsensitive]), in: out) { _, _ in s }
        }
        return out
    }

    static func expand(_ input: String) -> String {
        var text = input
        text = stripEmoji(text)
        text = replaceMatches(htmlTagRegex, in: text) { _, _ in " " }
        text = replaceMatches(upperWordRegex, in: text) { m, ns in
            let word = ns.substring(with: m.range)
            if keepUpper.contains(word) || romanOnlyRegex.firstMatch(in: word, range: NSRange(location: 0, length: (word as NSString).length)) != nil {
                return word
            }
            return word.trTitle
        }
        text = replaceMatches(abbrevRegex, in: text) { m, ns in
            abbreviations[ns.substring(with: m.range)] ?? ns.substring(with: m.range)
        }
        text = replaceMatches(institutionRegex, in: text) { m, ns in
            institutions[ns.substring(with: m.range(at: 1))] ?? ns.substring(with: m.range)
        }
        text = replaceMatches(techRegex, in: text) { m, ns in
            techAcronyms[ns.substring(with: m.range(at: 1))] ?? ns.substring(with: m.range)
        }
        text = replaceMatches(dateRegex, in: text) { m, ns in
            let day = Int(ns.substring(with: m.range(at: 1))) ?? 1
            let month = Int(ns.substring(with: m.range(at: 2))) ?? 1
            let year = Int64(ns.substring(with: m.range(at: 3))) ?? 0
            return TurkishDigits.cardinal(Int64(day)) + " " + months[month] + " " + TurkishDigits.cardinal(year)
        }
        text = replaceMatches(perUnitRegex, in: text) { m, ns in
            let numValue = ns.substring(with: m.range(at: 1))
            let currency = lookupCI(currencies, ns.substring(with: m.range(at: 2)))
            let unit = lookupCI(units, ns.substring(with: m.range(at: 3)))
            return unit + " başına " + numValue + " " + currency
        }
        text = replaceMatches(percentRegex, in: text) { m, ns in
            "yüzde " + ns.substring(with: m.range(at: 1))
        }
        text = replaceMatches(permilleRegex, in: text) { m, ns in
            "binde " + ns.substring(with: m.range(at: 1))
        }
        text = replaceMatches(rateUnitRegex, in: text) { m, ns in
            let parts = (rateUnits[ns.substring(with: m.range(at: 2))] ?? "").components(separatedBy: " ")
            let locative = parts.first ?? ""
            let unit = parts.dropFirst().joined(separator: " ")
            return locative + " " + ns.substring(with: m.range(at: 1)) + " " + unit
        }
        text = replaceMatches(perQtyRegex, in: text) { m, ns in
            let denom = lookupCI(units, ns.substring(with: m.range(at: 4)))
            let denomWord = locativeUnits[denom] ?? denom + " başına"
            return ns.substring(with: m.range(at: 3)) + " " + denomWord + " "
                + ns.substring(with: m.range(at: 1)) + " " + lookupCI(units, ns.substring(with: m.range(at: 2)))
        }
        text = replaceMatches(perUnitRateRegex, in: text) { m, ns in
            let raw = ns.substring(with: m.range(at: 3))
            let denom = timeDenoms[raw.lowercased()] ?? lookupCI(units, raw)
            let denomWord = locativeUnits[denom] ?? denom + " başına"
            return denomWord + " " + ns.substring(with: m.range(at: 1)) + " "
                + lookupCI(units, ns.substring(with: m.range(at: 2)))
        }
        text = replaceMatches(currencySymbolRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 2)) + " " + lookupCI(currencies, ns.substring(with: m.range(at: 1)))
        }
        text = replaceMatches(unitAfterNumRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 1)) + " " + lookupCI(units, ns.substring(with: m.range(at: 2)))
        }
        text = replaceMatches(bareUnitRegex, in: text) { m, ns in
            lookupCI(units, ns.substring(with: m.range(at: 1)))
        }
        text = replaceMatches(currencyWordRegex, in: text) { m, ns in
            lookupCI(currencies, ns.substring(with: m.range(at: 1)))
        }
        text = replaceMatches(thousandsRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 1))
                + ns.substring(with: m.range(at: 2)).replacingOccurrences(of: ".", with: "")
        }
        text = replaceMatches(timeRangeRegex, in: text) { m, ns in
            timeToWords(ns.substring(with: m.range(at: 1)), ns.substring(with: m.range(at: 2)))
                + " ile "
                + timeToWords(ns.substring(with: m.range(at: 3)), ns.substring(with: m.range(at: 4)))
        }
        text = replaceMatches(timeRegex, in: text) { m, ns in
            timeToWords(ns.substring(with: m.range(at: 1)), ns.substring(with: m.range(at: 2)))
        }
        text = replaceMatches(ordinalContextRegex, in: text) { m, ns in
            TurkishDigits.ordinal(Int64(ns.substring(with: m.range(at: 1))) ?? 0) + " "
        }
        text = replaceMatches(listMarkerRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 1))
                + TurkishDigits.ordinal(Int64(ns.substring(with: m.range(at: 2))) ?? 0) + ", "
        }
        text = replaceMatches(ordinalAposRegex, in: text) { m, ns in
            TurkishDigits.ordinal(Int64(ns.substring(with: m.range(at: 1))) ?? 0)
        }
        text = replaceMatches(distribAposRegex, in: text) { m, ns in
            TurkishDigits.distributive(TurkishDigits.cardinal(Int64(ns.substring(with: m.range(at: 1))) ?? 0))
        }
        text = replaceMatches(romanAfterNounRegex, in: text) { m, ns in
            let value = romanToInt(ns.substring(with: m.range(at: 2)))
            if value == 0 { return ns.substring(with: m.range) }
            return TurkishDigits.ordinal(Int64(value)) + " " + ns.substring(with: m.range(at: 1)).lowercased()
        }
        text = replaceMatches(romanCenturyRegex, in: text) { m, ns in
            let value = romanToInt(ns.substring(with: m.range(at: 1)))
            return value == 0 ? ns.substring(with: m.range) : TurkishDigits.ordinal(Int64(value)) + " "
        }
        text = replaceMatches(romanOrdinalRegex, in: text) { m, ns in
            let value = romanToInt(ns.substring(with: m.range(at: 1)))
            return value == 0 ? ns.substring(with: m.range) : TurkishDigits.ordinal(Int64(value)).trCapitalized + " "
        }
        text = replaceMatches(dotTimeRangeRegex, in: text) { m, ns in
            "saat " + timeToWords(ns.substring(with: m.range(at: 1)), ns.substring(with: m.range(at: 2)))
                + " ile saat "
                + timeToWords(ns.substring(with: m.range(at: 3)), ns.substring(with: m.range(at: 4)))
                + " arasında"
        }
        text = replaceMatches(rangeRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 1)) + " ile " + ns.substring(with: m.range(at: 2))
        }
        text = replaceMatches(minusRegex, in: text) { _, _ in "eksi " }
        text = replaceMatches(plusRegex, in: text) { _, _ in "artı " }
        text = replaceMatches(approxRegex, in: text) { _, _ in "yaklaşık " }
        text = replaceMatches(halfRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 1)) + " buçuk"
        }
        text = replaceMatches(fractionRegex, in: text) { m, ns in
            let numValue = Int(ns.substring(with: m.range(at: 1))) ?? 1
            let denValue = Int(ns.substring(with: m.range(at: 2))) ?? 1
            if let fixed = fractionWords["\(numValue)/\(denValue)"] { return fixed }
            return TurkishDigits.locative(TurkishDigits.cardinal(Int64(denValue)))
                + " " + TurkishDigits.cardinal(Int64(numValue))
        }
        text = replaceMatches(ratioRegex, in: text) { m, ns in
            TurkishDigits.dative(TurkishDigits.cardinal(Int64(ns.substring(with: m.range(at: 1))) ?? 0))
                + " " + TurkishDigits.cardinal(Int64(ns.substring(with: m.range(at: 2))) ?? 0)
        }
        text = replaceMatches(powerRegex, in: text) { m, ns in
            let base = Int64(ns.substring(with: m.range(at: 1))) ?? 0
            let exponent = superscripts[Character(ns.substring(with: m.range(at: 2)))] ?? 2
            return TurkishDigits.cardinal(base) + " üzeri " + TurkishDigits.cardinal(Int64(exponent))
        }
        text = replaceMatches(rootRegex, in: text) { m, ns in
            TurkishDigits.genitive(TurkishDigits.cardinal(Int64(ns.substring(with: m.range(at: 1))) ?? 0))
                + " karekökü"
        }
        text = replaceMatches(decimalRegex, in: text) { m, ns in
            let whole = ns.substring(with: m.range(at: 1))
            let frac = ns.substring(with: m.range(at: 2))
            let tail = (frac.count >= 3 || frac.hasPrefix("0"))
                ? TurkishDigits.spell(frac)
                : TurkishDigits.cardinal(Int64(frac) ?? 0)
            return TurkishDigits.cardinal(Int64(whole) ?? 0) + " virgül " + tail
        }
        text = replaceMatches(intRegex, in: text) { m, ns in
            let raw = ns.substring(with: m.range)
            if raw.count > 1 && raw.hasPrefix("0") { return TurkishDigits.spell(raw) }
            return TurkishDigits.cardinal(Int64(raw) ?? 0)
        }
        text = replaceMatches(mathBetweenRegex, in: text) { m, ns in
            " " + (mathOps[ns.substring(with: m.range(at: 1))] ?? "") + " "
        }
        text = replaceMatches(infinityRegex, in: text) { _, _ in "sonsuz" }
        text = replaceMatches(ampersandRegex, in: text) { _, _ in " ve " }
        text = replaceMatches(hashNumRegex, in: text) { _, _ in "numara " }
        text = replaceMatches(dropSymbolsRegex, in: text) { _, _ in "" }
        text = replaceMatches(strayStarRegex, in: text) { _, _ in "" }
        text = replaceMatches(quotesRegex, in: text) { _, _ in "" }
        text = replaceMatches(parensRegex, in: text) { _, _ in "" }
        text = replaceMatches(underscoreRegex, in: text) { _, _ in " " }
        text = replaceMatches(ellipsisRegex, in: text) { _, _ in "." }
        text = replaceMatches(aposGenitiveRegex, in: text) { m, ns in
            TurkishDigits.genitive(ns.substring(with: m.range(at: 1)))
        }
        text = replaceMatches(apostropheRegex, in: text) { m, ns in
            ns.substring(with: m.range(at: 1)) + ns.substring(with: m.range(at: 2))
        }
        text = replaceMatches(strayApostropheRegex, in: text) { _, _ in "" }
        text = replaceMatches(multispaceRegex, in: text) { _, _ in " " }
        text = replaceMatches(regex("\\s+([.,!?;:])"), in: text) { m, ns in
            ns.substring(with: m.range(at: 1))
        }
        text = replaceMatches(regex("\\n{2,}"), in: text) { _, _ in "\n" }
        return text.trimmedSpaces
    }

    static func normalize(_ text: String, pronunciations: [String: String]? = nil) -> String {
        var table = defaultPronunciations
        if let pronunciations {
            for (k, v) in pronunciations { table[k] = v }
        }
        var out = respell(text, table)
        out = replaceMatches(phoneRegex, in: out) { m, ns in
            spellPhone(ns.substring(with: m.range))
        }
        return expand(out)
    }
}
