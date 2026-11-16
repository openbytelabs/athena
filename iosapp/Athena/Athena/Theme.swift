import SwiftUI
import UIKit

extension Color {
    init(hex: UInt32, alpha: Double = 1) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: alpha
        )
    }
}

enum AthenaTheme {
    static let bg = Color(uiColor: .systemBackground)
    static let groupedBg = Color(uiColor: .systemGroupedBackground)
    static let panel = Color(uiColor: .secondarySystemGroupedBackground)
    static let panel2 = Color(uiColor: .tertiarySystemGroupedBackground)
    static let control = Color(uiColor: .secondarySystemFill)
    static let controlHover = Color(uiColor: .tertiarySystemFill)
    static let border = Color(uiColor: .separator)
    static let borderSoft = Color(uiColor: .separator).opacity(0.45)
    static let text = Color(uiColor: .label)
    static let muted = Color(uiColor: .secondaryLabel)
    static let faint = Color(uiColor: .tertiaryLabel)
    static let primary = Color(uiColor: .systemBlue)
    static let primaryHover = Color(uiColor: .systemBlue)
    static let ok = Color(uiColor: .systemGreen)
    static let danger = Color(uiColor: .systemRed)
    static let warn = Color(uiColor: .systemOrange)
    static let hud = Color(uiColor: .systemBlue)
    static let bubbleUser = Color(uiColor: .systemBlue)
    static let bubbleAthena = Color(uiColor: .secondarySystemGroupedBackground)
    static let mono = Font.system(.caption, design: .monospaced).weight(.medium)
}

enum AthenaPhase: String, CaseIterable {
    case idle
    case listening
    case thinking
    case speaking
    case error

    var label: String {
        switch self {
        case .idle: return "Hazır"
        case .listening: return "Dinliyor"
        case .thinking: return "Düşünüyor"
        case .speaking: return "Konuşuyor"
        case .error: return "Bağlantı sorunu"
        }
    }

    var accent: Color {
        switch self {
        case .idle: return AthenaTheme.muted
        case .listening: return AthenaTheme.primary
        case .thinking: return AthenaTheme.warn
        case .speaking: return AthenaTheme.ok
        case .error: return AthenaTheme.danger
        }
    }
}

struct AthenaLogo: View {
    var size: CGFloat = 64

    var body: some View {
        Image("AthenaLogo")
            .resizable()
            .scaledToFill()
            .frame(width: size, height: size)
            .clipShape(RoundedRectangle(cornerRadius: size * 0.24, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: size * 0.24, style: .continuous)
                    .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
            )
            .accessibilityHidden(true)
    }
}

struct AthenaField: View {
    let label: String
    let placeholder: String
    @Binding var text: String
    var secure = false
    var keyboard: UIKeyboardType = .default
    var contentType: UITextContentType?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label)
                .font(.footnote.weight(.medium))
                .foregroundStyle(AthenaTheme.muted)
            Group {
                if secure {
                    SecureField("", text: $text, prompt: Text(placeholder).foregroundStyle(AthenaTheme.faint))
                } else {
                    TextField("", text: $text, prompt: Text(placeholder).foregroundStyle(AthenaTheme.faint))
                }
            }
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .keyboardType(keyboard)
            .textContentType(contentType)
            .font(.body)
            .foregroundStyle(AthenaTheme.text)
            .padding(.horizontal, 12)
            .padding(.vertical, 11)
            .background(AthenaTheme.control)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        }
    }
}

struct AthenaButton: View {
    enum Kind {
        case primary
        case secondary
        case ok
        case danger
    }

    let title: String
    var icon: String?
    var kind: Kind = .secondary
    var disabled = false
    var fullWidth = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 7) {
                if let icon {
                    Image(systemName: icon).font(.subheadline.weight(.semibold))
                }
                Text(title).font(.subheadline.weight(.semibold))
            }
            .frame(maxWidth: fullWidth ? .infinity : nil)
            .frame(minHeight: 44)
            .padding(.horizontal, 16)
            .foregroundStyle(foreground)
            .background(background)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .opacity(disabled ? 0.45 : 1)
        }
        .buttonStyle(.plain)
        .disabled(disabled)
    }

    private var foreground: Color {
        switch kind {
        case .primary, .ok, .danger: return .white
        case .secondary: return AthenaTheme.text
        }
    }

    private var background: Color {
        switch kind {
        case .primary: return AthenaTheme.primary
        case .ok: return AthenaTheme.ok
        case .danger: return AthenaTheme.danger
        case .secondary: return AthenaTheme.control
        }
    }
}

struct AthenaCard<Content: View>: View {
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            content
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(AthenaTheme.panel)
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
    }
}

struct AthenaSectionTitle: View {
    let icon: String
    let title: String

    var body: some View {
        HStack(spacing: 7) {
            Image(systemName: icon)
                .font(.footnote.weight(.semibold))
                .foregroundStyle(AthenaTheme.primary)
            Text(title)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(AthenaTheme.text)
        }
    }
}

struct AthenaStatusDot: View {
    var phase: AthenaPhase

    var body: some View {
        Circle()
            .fill(phase.accent)
            .frame(width: 7, height: 7)
    }
}
