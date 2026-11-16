import Combine
import SwiftUI

private struct OrbRGB {
    var r: Double
    var g: Double
    var b: Double

    init(_ hex: UInt32) {
        r = Double((hex >> 16) & 0xFF) / 255
        g = Double((hex >> 8) & 0xFF) / 255
        b = Double(hex & 0xFF) / 255
    }

    init(r: Double, g: Double, b: Double) {
        self.r = r
        self.g = g
        self.b = b
    }

    func color(_ alpha: Double) -> Color {
        Color(.sRGB, red: r, green: g, blue: b, opacity: max(0, min(1, alpha)))
    }

    mutating func lerp(_ target: OrbRGB, _ k: Double) {
        r += (target.r - r) * k
        g += (target.g - g) * k
        b += (target.b - b) * k
    }
}

private struct OrbPalette {
    var core: OrbRGB
    var mid: OrbRGB
    var glow: OrbRGB
    var hi: OrbRGB

    static let idle = OrbPalette(core: OrbRGB(0x93a7bd), mid: OrbRGB(0x46586e), glow: OrbRGB(0x232e3d), hi: OrbRGB(0xe8eef4))
    static let listening = OrbPalette(core: OrbRGB(0x7cf5c8), mid: OrbRGB(0x1fa27a), glow: OrbRGB(0x0a3527), hi: OrbRGB(0xeafff5))
    static let thinking = OrbPalette(core: OrbRGB(0x6fe7f2), mid: OrbRGB(0x2b7fa3), glow: OrbRGB(0x10293d), hi: OrbRGB(0xeafcff))
    static let speaking = OrbPalette(core: OrbRGB(0xc8f56a), mid: OrbRGB(0x5da32b), glow: OrbRGB(0x223a10), hi: OrbRGB(0xf6ffe0))
    static let error = OrbPalette(core: OrbRGB(0xff8a80), mid: OrbRGB(0xb33a32), glow: OrbRGB(0x381210), hi: OrbRGB(0xffe9e7))

    static func forPhase(_ phase: AthenaPhase) -> OrbPalette {
        switch phase {
        case .listening: return .listening
        case .thinking: return .thinking
        case .speaking: return .speaking
        case .error: return .error
        case .idle: return .idle
        }
    }
}

private struct OrbShell {
    var size: Double
    var lobes: Double
    var depth: Double
    var speed: Double
    var alpha: Double
}

private struct OrbParticle {
    var angle: Double
    var radius: Double
    var speed: Double
    var size: Double
    var twinkle: Double
}

private struct OrbRing {
    var radius: Double
    var alpha: Double
}

final class OrbModel: ObservableObject {
    private let tau = Double.pi * 2
    private let shells = [
        OrbShell(size: 1.0, lobes: 5, depth: 0.075, speed: 0.5, alpha: 0.5),
        OrbShell(size: 0.8, lobes: 7, depth: 0.11, speed: -0.8, alpha: 0.65),
        OrbShell(size: 0.58, lobes: 4, depth: 0.09, speed: 1.1, alpha: 0.85)
    ]
    private var palette = OrbPalette.idle
    private var hover = false
    private var tiltX = 0.0
    private var tiltY = 0.0
    private var tiltTargetX = 0.0
    private var tiltTargetY = 0.0
    private var pulseAmount = 0.0
    private var level = 0.0
    private var t = Double.random(in: 0..<100)
    private var last: TimeInterval = 0
    private var rings: [OrbRing] = []
    private var particles: [OrbParticle] = []

    init() {
        for _ in 0..<70 {
            particles.append(
                OrbParticle(
                    angle: Double.random(in: 0..<tau),
                    radius: 1.15 + Double.random(in: 0..<0.85),
                    speed: (0.12 + Double.random(in: 0..<0.4)) * (Bool.random() ? 1 : -1),
                    size: 0.8 + Double.random(in: 0..<1.8),
                    twinkle: Double.random(in: 0..<tau)
                )
            )
        }
    }

    func setHover(_ on: Bool) {
        hover = on
        if !on {
            tiltTargetX = 0
            tiltTargetY = 0
        }
    }

    func setTilt(x: Double, y: Double) {
        tiltTargetX = max(-1, min(1, x))
        tiltTargetY = max(-1, min(1, y))
    }

    func release() {
        setHover(false)
    }

    func pulse() {
        pulseAmount = min(1.5, max(pulseAmount, 1))
        rings.append(OrbRing(radius: 0, alpha: 0.8))
        if rings.count > 4 {
            rings.removeFirst()
        }
    }

    func draw(_ context: inout GraphicsContext, size: CGSize, date: Date, phase: AthenaPhase, mic: Double, out: Double) {
        let now = date.timeIntervalSinceReferenceDate
        if last == 0 {
            last = now
        }
        var dt = min(0.05, max(0, now - last))
        last = now
        if dt <= 0 {
            dt = 0.016
        }
        t += dt * (1 + level * 1.6)
        let target = OrbPalette.forPhase(phase)
        let k = min(1, dt * 3.2)
        palette.core.lerp(target.core, k)
        palette.mid.lerp(target.mid, k)
        palette.glow.lerp(target.glow, k)
        palette.hi.lerp(target.hi, k)

        let targetLevel: Double
        switch phase {
        case .listening: targetLevel = min(1, mic * 1.15)
        case .speaking: targetLevel = min(1, out * 1.25)
        case .thinking: targetLevel = 0.3
        default: targetLevel = 0.12
        }
        level += (targetLevel - level) * min(1, dt * (targetLevel > level ? 10 : 4))
        tiltX += (tiltTargetX - tiltX) * min(1, dt * 5)
        tiltY += (tiltTargetY - tiltY) * min(1, dt * 5)
        if pulseAmount > 0.001 {
            pulseAmount *= exp(-dt / 0.5)
        } else {
            pulseAmount = 0
        }

        let w = size.width
        let h = size.height
        guard w > 1, h > 1 else { return }
        let cx = w / 2 + tiltX * 14
        let cy = h / 2 + tiltY * 14
        let base = min(w, h) * 0.3
        let hoverBoost = hover ? 0.05 : 0.0
        let radius = base * (1 + level * 0.42 + pulseAmount * 0.22 + hoverBoost)

        let auraEnd = min(radius * 2.4, min(w, h) * 0.46)
        let aura = Gradient(stops: [
            .init(color: palette.glow.color(hover ? 0.95 : 0.75), location: 0),
            .init(color: palette.mid.color(hover ? 0.32 : 0.2), location: 0.5),
            .init(color: palette.mid.color(0), location: 1)
        ])
        context.fill(
            Path(ellipseIn: CGRect(x: cx - auraEnd, y: cy - auraEnd, width: auraEnd * 2, height: auraEnd * 2)),
            with: .radialGradient(aura, center: CGPoint(x: cx, y: cy), startRadius: 0, endRadius: auraEnd)
        )

        var glowLayer = context
        glowLayer.blendMode = .plusLighter
        let glowOn = hover || level > 0.15
        for shell in shells {
            drawShell(&glowLayer, cx: cx, cy: cy, radius: radius, shell: shell, glowOn: glowOn)
        }

        let coreRadius = radius * 0.3 * (1 + level * 0.3)
        let coreCenter = CGPoint(x: cx, y: cy - radius * 0.05)
        let coreGradient = Gradient(stops: [
            .init(color: Color(.sRGB, red: 1, green: 1, blue: 1, opacity: 0.9), location: 0),
            .init(color: palette.hi.color(0.55), location: 0.45),
            .init(color: palette.hi.color(0), location: 1)
        ])
        var coreLayer = context
        coreLayer.blendMode = .plusLighter
        let corePath = Path(ellipseIn: CGRect(
            x: coreCenter.x - coreRadius * 1.6,
            y: coreCenter.y - coreRadius * 1.6,
            width: coreRadius * 3.2,
            height: coreRadius * 3.2
        ))
        coreLayer.fill(
            corePath,
            with: .radialGradient(coreGradient, center: coreCenter, startRadius: 0, endRadius: coreRadius * 1.6)
        )

        for index in particles.indices {
            var particle = particles[index]
            particle.angle += particle.speed * dt * (1 + level * 2.4)
            particles[index] = particle
            let distance = radius * particle.radius * (1 + level * 0.25)
            let point = CGPoint(
                x: cx + cos(particle.angle) * distance,
                y: cy + sin(particle.angle) * distance * 0.9
            )
            let twinkle = 0.25 + 0.55 * (0.5 + 0.5 * sin(t * 2 + particle.twinkle)) + level * 0.25
            let dot = Path(ellipseIn: CGRect(
                x: point.x - particle.size / 2,
                y: point.y - particle.size / 2,
                width: particle.size,
                height: particle.size
            ))
            context.fill(dot, with: .color(palette.core.color(min(1, twinkle))))
        }

        for index in rings.indices {
            rings[index].radius += dt * radius * 2.2
            rings[index].alpha -= dt * 1.8
        }
        rings.removeAll { $0.alpha <= 0 }
        for ring in rings {
            let circle = Path(ellipseIn: CGRect(
                x: cx - ring.radius,
                y: cy - ring.radius,
                width: ring.radius * 2,
                height: ring.radius * 2
            ))
            context.stroke(circle, with: .color(palette.core.color(ring.alpha * 0.7)), lineWidth: 2)
        }
    }

    private func drawShell(_ context: inout GraphicsContext, cx: Double, cy: Double, radius: Double, shell: OrbShell, glowOn: Bool) {
        let breathe = 1 + level * 0.22
        var path = Path()
        let points = 90
        for i in 0...points {
            let angle = Double(i) / Double(points) * tau
            let wobble = sin(shell.lobes * angle + t * shell.speed + shell.size * 7) * shell.depth * (0.45 + level * 1.3)
            let r = radius * shell.size * breathe * (1 + wobble)
            let point = CGPoint(x: cx + cos(angle) * r, y: cy + sin(angle) * r)
            if i == 0 {
                path.move(to: point)
            } else {
                path.addLine(to: point)
            }
        }
        path.closeSubpath()
        var layer = context
        if glowOn {
            layer.addFilter(.shadow(color: palette.core.color(0.55), radius: 14))
        }
        let gradient = Gradient(stops: [
            .init(color: palette.hi.color(0.85 * shell.alpha), location: 0),
            .init(color: palette.core.color(0.75 * shell.alpha), location: 0.35),
            .init(color: palette.mid.color(0.55 * shell.alpha), location: 0.7),
            .init(color: palette.mid.color(0), location: 1)
        ])
        layer.fill(
            path,
            with: .radialGradient(
                gradient,
                center: CGPoint(x: cx - radius * 0.15, y: cy - radius * 0.18),
                startRadius: radius * 0.05,
                endRadius: radius * shell.size * breathe * 1.12
            )
        )
    }
}

struct AthenaOrbView: View {
    var phase: AthenaPhase
    var micLevel: Double
    var outLevel: Double
    var onTap: () -> Void
    @StateObject private var model = OrbModel()

    var body: some View {
        TimelineView(.animation) { timeline in
            Canvas { context, size in
                model.draw(&context, size: size, date: timeline.date, phase: phase, mic: micLevel, out: outLevel)
            }
        }
        .contentShape(Circle())
        .gesture(
            DragGesture(minimumDistance: 0)
                .onChanged { value in
                    model.setHover(true)
                    model.setTilt(x: value.translation.width / 70, y: value.translation.height / 70)
                }
                .onEnded { value in
                    model.release()
                    if abs(value.translation.width) < 12 && abs(value.translation.height) < 12 {
                        model.pulse()
                        onTap()
                    }
                }
        )
        .accessibilityAddTraits(.isButton)
    }
}

struct AthenaEdgeRing: View {
    var active: Bool
    private let colors: [Color] = [
        Color(hex: 0xFF5F6D),
        Color(hex: 0xFFC371),
        Color(hex: 0x3DDC84),
        Color(hex: 0x4C8DFF),
        Color(hex: 0xB16DFF),
        Color(hex: 0xFF5F6D)
    ]

    var body: some View {
        TimelineView(.animation(minimumInterval: nil, paused: !active)) { timeline in
            let seconds = timeline.date.timeIntervalSinceReferenceDate.truncatingRemainder(dividingBy: 5) / 5
            RoundedRectangle(cornerRadius: 15, style: .continuous)
                .stroke(
                    AngularGradient(
                        gradient: Gradient(colors: colors),
                        center: .center,
                        angle: .degrees(seconds * 360)
                    ),
                    lineWidth: 3
                )
                .padding(7)
                .opacity(active ? 1 : 0)
                .animation(.easeInOut(duration: 0.4), value: active)
        }
        .allowsHitTesting(false)
        .ignoresSafeArea()
    }
}
