import SwiftUI

struct AuthView: View {
    private enum Mode: String, CaseIterable {
        case login = "Giriş yap"
        case register = "Hesap oluştur"
    }

    @EnvironmentObject private var api: AthenaAPI
    @State private var mode: Mode = .login
    @State private var email = ""
    @State private var password = ""
    @State private var name = ""
    @State private var serverURL = AthenaAPI.defaultURL
    @State private var showServer = false
    @State private var localError = ""

    var body: some View {
        ZStack {
            AthenaTheme.groupedBg.ignoresSafeArea()
            ScrollView {
                VStack(spacing: 18) {
                    brand
                    authCard
                    footer
                }
                .padding(.horizontal, 20)
                .padding(.top, 42)
                .padding(.bottom, 36)
                .frame(maxWidth: 520)
                .frame(maxWidth: .infinity)
            }
            .scrollDismissesKeyboard(.interactively)
        }
        .onAppear(perform: load)
    }

    private var brand: some View {
        VStack(spacing: 12) {
            AthenaLogo(size: 88)
            VStack(spacing: 4) {
                Text("Project Athena")
                    .font(.system(size: 28, weight: .bold))
                    .tracking(-0.4)
                    .foregroundStyle(AthenaTheme.text)
                Text("Sesli ve yazılı kişisel asistan")
                    .font(.system(size: 13.5))
                    .foregroundStyle(AthenaTheme.muted)
            }
        }
    }

    private var authCard: some View {
        AthenaCard {
            HStack(spacing: 4) {
                ForEach(Mode.allCases, id: \.self) { item in
                    Button {
                        withAnimation(.easeOut(duration: 0.16)) {
                            mode = item
                            localError = ""
                        }
                    } label: {
                        Text(item.rawValue)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(mode == item ? AthenaTheme.text : AthenaTheme.muted)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 9)
                            .background(mode == item ? AthenaTheme.control : Color.clear)
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(4)
            .background(AthenaTheme.bg)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).stroke(AthenaTheme.borderSoft, lineWidth: 1))

            AthenaField(label: "E-posta", placeholder: "ornek@eposta.com", text: $email, keyboard: .emailAddress, contentType: .username)
            if mode == .register {
                AthenaField(label: "Ad", placeholder: "Adın", text: $name, contentType: .name)
            }
            AthenaField(
                label: "Şifre",
                placeholder: mode == .register ? "En az 10 karakter" : "Şifren",
                text: $password,
                secure: true,
                contentType: mode == .register ? .newPassword : .password
            )

            serverSection

            if !localError.isEmpty {
                Text(localError)
                    .font(.system(size: 12.5))
                    .foregroundStyle(AthenaTheme.danger)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
                    .background(AthenaTheme.danger.opacity(0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(AthenaTheme.danger.opacity(0.30), lineWidth: 1))
            }
            if !api.notice.isEmpty {
                Text(api.notice)
                    .font(.system(size: 12.5))
                    .foregroundStyle(AthenaTheme.ok)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
                    .background(AthenaTheme.ok.opacity(0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(AthenaTheme.ok.opacity(0.30), lineWidth: 1))
            }
            if !api.error.isEmpty {
                Text(api.error)
                    .font(.system(size: 12.5))
                    .foregroundStyle(AthenaTheme.danger)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
                    .background(AthenaTheme.danger.opacity(0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                    .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(AthenaTheme.danger.opacity(0.30), lineWidth: 1))
            }

            AthenaButton(
                title: api.busy ? "Bekle..." : mode.rawValue,
                icon: mode == .login ? "person.crop.circle.badge.checkmark" : "person.badge.plus",
                kind: .primary,
                disabled: api.busy,
                fullWidth: true,
                action: submit
            )
        }
    }

    private var serverSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Button {
                withAnimation(.easeOut(duration: 0.18)) { showServer.toggle() }
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: "server.rack").font(.system(size: 12, weight: .semibold)).foregroundStyle(AthenaTheme.hud)
                    Text("Sunucu adresi")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundStyle(AthenaTheme.text)
                    Spacer()
                    Image(systemName: showServer ? "chevron.up" : "chevron.down")
                        .font(.system(size: 10, weight: .bold))
                        .foregroundStyle(AthenaTheme.faint)
                }
                .padding(.vertical, 4)
            }
            .buttonStyle(.plain)

            if showServer {
                AthenaField(label: "Sunucu adresi", placeholder: AthenaAPI.defaultURL, text: $serverURL, keyboard: .URL, contentType: .URL)
            }
        }
        .padding(.top, 2)
    }

    private var footer: some View {
        VStack(spacing: 5) {
            Text("athenaproxy.yigitkabak.tr")
                .font(AthenaTheme.mono)
                .foregroundStyle(AthenaTheme.faint)
            Text("Sesli arama ve canlı etkinlik için giriş zorunludur.")
                .font(.system(size: 11.5))
                .foregroundStyle(AthenaTheme.faint)
                .multilineTextAlignment(.center)
        }
    }

    private func load() {
        serverURL = api.url.isEmpty ? AthenaAPI.defaultURL : api.url
    }

    private func submit() {
        localError = ""
        let cleanEmail = email.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanServer = serverURL.trimmingCharacters(in: .whitespacesAndNewlines)
        if cleanServer.isEmpty {
            localError = "Sunucu adresi gerekli."
            showServer = true
            return
        }
        if cleanEmail.isEmpty || !cleanEmail.contains("@") {
            localError = "Geçerli bir e-posta gir."
            return
        }
        if password.count < 10 {
            localError = "Şifre en az 10 karakter olmalı."
            return
        }
        api.saveConfig(url: cleanServer)
        Task {
            let ok: Bool
            if mode == .login {
                ok = await api.login(email: cleanEmail, password: password)
            } else {
                ok = await api.register(email: cleanEmail, password: password, name: name)
            }
            if ok { password = "" }
        }
    }
}
